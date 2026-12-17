# 08 — Acceptance Criteria (full system, MVP)

**MVP test scope (2026-12-12, `00` §22 item 4):** this document is now a catalogue to pick
acceptance criteria from, not the MVP test plan. The MVP test plan is
[`10-mvp-test-plan.md`](10-mvp-test-plan.md); ACs not listed there are not run for the MVP, and
`10` §7 replaces §10 (exit criteria) below for the MVP.

Status: draft for review; revised 2026-12-11 for the round-7 decisions of `00-inputs.md` §19
(later rounds supersede earlier ones). Authoritative inputs: `00-inputs.md`. Requirements:
`02-spec.md` (requirement IDs UC-n, FR-nnn, NFR-nnn, UI-n, Q-n). Terminology: `01-glossary.md`
(used exactly). Proposed architecture: `03-architecture-decisions.md`. Storage envelope and GitOps
layout: `05-data-model.md`. Generated runtime objects and the inbound/inference paths:
`06-runtime-mapping.md`. Runtime facts: `research/kagent.md`, `research/kagent-harness.md`,
`research/kagent-modelconfig.md`, `research/agentgateway.md`. Secret providers are never named;
the generic term is **secret/ESO**.

**Revision 2026-12-11 (round 7, `00` §19).** Scope discipline (§19.1): acceptance criteria exist
only for what `02` requires. Every AC that verified a feature, limit or policy that was not
requested — performance targets, timing parameters, rate limits, dedupe, retention, max counts or
size caps other than the decided 64 KiB Prompt limit (the 1 MiB payload limit is withdrawn too, `00` §19.6), a separate audit log,
reveal timers, overwrite guards, the agent card, rotation overlap, concurrency limits, delete
blocking, immutable names, the rendered preview, telemetry links and prescribed log/metric sets —
is withdrawn, and such clauses were removed from the remaining ACs. Where `02` says "unknown —
spike required", the AC asserts only the requirement and is marked *Pending spike* (§2.2); no AC
asserts a fallback. Added or rewritten for the new requirements: credentials as a console
Credential or a Kubernetes Secret name + key (FR-048; AC-CRED-22…24), the value text field with
**Generate** and display at any time (FR-016, FR-043; AC-CRED-21, AC-PERM-23), deletion deleting
the value (FR-045; AC-DEL-05), Models with required API endpoint and credential and with
provider-specific fields defined in the Helm chart (FR-050, FR-054, FR-056, FR-057; AC-MODEL-01,
-02, -13, -14, -16, -17, -19, -20), the Model URL/path message on the Worker (FR-058; AC-WORKER-22),
A2A bodies on `webhook` Endpoints encapsulated rather than rejected (A-41; AC-ENDPOINT-36), OIDC
with the admin group in the Helm values (A-23; AC-AUTH-03), kind defaults for out-of-band
manifests (A-43; AC-GITOPS-07) and duplicate names rejected for every kind (A-22; AC-UI-06).
**Second round-7 answer set (`00` §19.5):** A-28 is rejected — the console reads and writes only
the GitOps repo (console objects and the runtime manifests generated for them) and shows no
status, so every AC or clause that asserted a console status, sync state or sync timeout is
withdrawn ("Withdrawn (2026-12-11 r7: A-28)") and waits use cluster observation (§2.3); A-31 —
edit conflicts are detected by git only (FR-034; AC-WORKER-12 rewritten); namespaces — one
runtime namespace from the Helm values and **the console namespace** for everything else.
**Third round-7 answer set (`00` §19.6).** Objects in use cannot be deleted (Q-46; AC-DEL-03
reinstated); renaming is allowed, relations use a stable hidden id, and names in Endpoint URLs and
Runtime Agent ids change with a rename (Q-47; AC-WORKER-23, AC-GITOPS-10); each chain item is
followed by a newline (Q-48; AC-PROMPT-05); the most specific egress rule wins (Q-49; AC-EGRESS-09
reinstated; *superseded round 8, inputs §20.5*); webhook signatures follow Standard Webhooks v1 (Q-50; §2.4, AC-CRED-21,
AC-ENDPOINT-10/11); a side's checkbox is greyed out without its base URL and a Helm upgrade that
removes a used base URL, model id, field or allowed value fails naming the blocking objects (Q-51,
`08` I-38; AC-INVOKE-23 reinstated, AC-MODEL-17); every Endpoint payload limit is removed
(AC-ENDPOINT-26 withdrawn); sharing a Credential between Endpoints is no longer rejected (Q-54;
AC-ENDPOINT-04); `400 modeNotAllowedForEndpointType` is gone (Q-55). Design defaults (r7, not
product-owner decisions): Credentials are always console-created (Q-57; AC-CRED-02, -16, -17
withdrawn); values are injected exactly as stored, no `basic` encoding (DM-Q-24; AC-EGRESS-15);
generated manifests are regenerated with each change and on start-up (Q-56; AC-WORKER-19,
AC-GITOPS-14); a clean merge is validated again (D-Q-47; AC-WORKER-12). **Fourth round-7 answer
(`00` §19.7 Q-58):** `webhook` Endpoints also accept GitHub's `X-Hub-Signature-256` signature
(§2.4; new AC-ENDPOINT-37; §9 I-41 resolved).
**Round 8, form and field rules (2026-12-12, inputs §20.4, §20.13–§20.15, §20.20):** URL fields
behind a fixed `https://` label, DNS-label name inputs, `*` / "* required" marks and greyed labels
of disabled checkboxes (new AC-UI-07); dark-mode switch (new AC-UI-08); an `http://` Model API
endpoint is rejected (AC-MODEL-02).
**Round 8, no delete while any relationship exists (2026-12-12, inputs §20.3):** an object that
holds a relationship or is referenced by one cannot be deleted by anyone; `409` `inUse` with
`contains` / `referrers`; Delete disabled with the list (UI-40). No new ACs; rewritten AC-DEL-01
and AC-PERM-20; revised AC-DEL-03, AC-ENDPOINT-23, AC-PERM-09, AC-AUTH-07, AC-CRED-23.
**Round 8, Connection egress (2026-12-12, inputs §20.4, §20.5, §20.21):** origins are
`https://` only; rules are optional (none = every method and path allowed, any = default deny),
a rule is a path prefix + methods with a hidden id; one credential per Connection, sent to every
origin (*superseded 2026-12-16, inputs §31: per origin, see below*). No new ACs; AC-EGRESS-09 rewritten (most-specific precedence withdrawn); revised
AC-EGRESS-11, AC-CRED-24 and §4.5.
**Round 8, Admin relate per relationship (2026-12-12, inputs §20.1, §20.2, §20.17, §20.21):**
adminRelate is a flag on each relationship (Worker chain entries and references; the credential
relationship of a Model, Connection, GitRepository or Endpoint, where it locks only the
credential and how it is sent), not on an object; locked chain entries can be reordered. No new
ACs; rewritten AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-ENDPOINT-21; revised AC-PERM-01, -02,
-24, -26 (checkboxes next to Save), AC-ENDPOINT-22, the fixture flag meaning (§4.2–§4.7), the
per-kind fixture table before AC-PERM-01, §6 and I-21/I-22.
**Round 9, MVP deployment, DNS and TLS (2026-12-12, inputs §21.1, §21.3–§21.6):** the MVP
environment is the local kind dev cluster behind a Cloudflare tunnel, with external-dns into the
Cloudflare zone, BIND9 / MetalLB for the internal zone and a wildcard Let's Encrypt certificate
(§3.1); the AWS API Gateway profile is post-MVP and not tested. No new ACs; AC-INST-10 rewritten
(one MVP profile, no longer split); §10 item 12 revised. *(2026-12-12, docs baseline, inputs
§22.3:* the MVP is installed on a fresh cluster, not on the spike cluster
`agent-dev-console-dev`; "dev cluster" in §3.1 and AC-INST-10 is to be read accordingly.)*
**Round 9, secrets via ESO only (2026-12-12, inputs §21.2):** the MVP secret provider is Vault in
the same kind cluster (§3.1); ESO is the console's only interface to it (FR-240); one PushSecret
and one Vault path per Credential with `deletionPolicy: Delete`. No new ACs; revised AC-CRED-01,
AC-CRED-04, AC-DEL-05 (now *Pending spike* SP-24).
**Round 9, Anthropic only for the MVP (2026-12-12, inputs §21.7, §21.8):** new priority
**Post-MVP** (§2.2); AC-MODEL-19 is Post-MVP; Post-MVP clauses in AC-MODEL-02, -13, -14, -16,
-17, -18, -20; OpenAI and Bedrock fixtures are post-MVP (§3.3, §4.1, §4.3); AC-WORKER-22 uses the
Anthropic fixture; §8 rows for Bedrock and OpenAI; §10 item 7 revised.
**Round 9, SigV4 post-MVP (2026-12-12, inputs §21.9):** AWS SigV4-signed Connections are
post-MVP (SP-06 deferred); §1 note and a §8 "Not tested (post-MVP)" row; no AC change.
Inventory §5.0 recounted for round 9 (Post-MVP column).
**2026-12-12 G1 spike results and consistency pass:** the ACs that waited for SP-01, -02, -03,
-05, -07, -24, -32, -35, -36 and -39 carry the result in their header lines; *Pending spike*
recounted 23 → 1 (§5.0, §10 item 1); AC-PERM-24, AC-CRED-07, -08 now wait for owner decisions
`09` A-59…A-61, not for a spike. No new or withdrawn ACs.
**2026-12-14 owner reviews A, B, C (`00` §26):** the owner decisions the ACs waited for are
answered or accepted — A-59, A-60 (force-sync bump on the PushSecret, sync waves), A-61 (old
key up to about 5 min accepted), A-67 (a Prompt edit reaches new conversations only), A-70
(`adc-admins` whitelist and `auth.adminGroup`); *Pending owner decision* 5 → 0 (§5.0). AC-AUTH-03,
AC-PERM-24, AC-CRED-07, AC-CRED-08 and AC-PROMPT-04 revised. No new or withdrawn ACs.
**2026-12-16, Connection credentials per origin (inputs §31; supersedes the "one credential per
Connection" of round 8):** each origin of a Connection has its own optional credential, sent
only on requests to that origin; there is no Connection-level credential; Admin relate sits on
each origin's credential. No new ACs; AC-EGRESS-09 and AC-EGRESS-11 revised (a credential per
origin, the form shows one per origin card), AC-CRED-24 and the §4.5 fixture note revised
(single-origin fixtures: the token is that origin's credential, so their behaviour is
unchanged); AC-CRED-07 wording.
**2026-12-16, release 0.2 behaviour (bead adc-eye.5.1):** two new ACs, both MVP-must.
AC-CRED-25 — only admins set, change or remove a Kubernetes Secret reference (`secretRef`) in a
credential slot (inputs §33, `02` FR-048, FR-023): a user gets `403 secretRefAdminOnly` naming
the object and the slot, nothing is committed; an unchanged `secretRef` does not block the
user's other edits; the UI disables the Kubernetes Secret option with the reason. AC-CRED-22…24
are admin flows and stay valid. AC-ENDPOINT-38 — the pull-request path filter of a Worker's
GitRepositories on `webhook` Endpoints (bead adc-eye.1,
`docs/owner-review/2026-12-14-orch/adc-eye.1.md`; inputs §34 item 6): only a newly opened pull
request of a listed repository that changes a file under the `filterTo` path is forwarded,
anything else gets `202 {"forwarded":false,…}`, a failed file lookup `502 filterLookup`; GitHub
only live, Bitbucket Cloud not tested against a live endpoint. Also revised: AC-PERM-27 (reason
`secretRefAdminOnly`), §3.4 (two pull requests in the fixture repository), §6 (rows 58–61 for
the `secretRef` rows of `02` §5) and §10 items 2 and 4. Totals: 325 IDs, 200 active = 186
MVP-must + 13 MVP-should + 1 Post-MVP (§5.0).
Earlier revision notes (rounds 1–6) are in the git history of this file.

AC IDs are stable: removed ACs remain as one line "Withdrawn (date rN: reason)"; new ACs are
appended at the end of their area; revised ACs keep their ID and are marked "*Revised 2026-12-11
r7*" (new ones "*New 2026-12-11 r7*").

---

## 1. Scope

These acceptance criteria (ACs) define when the MVP of the developer console is accepted. They
are written **black-box** against six observation surfaces only:

1. the console **UI** (browser),
2. the console **REST API** (every UI action has an API equivalent, spec §3),
3. the **GitOps repo** (commits, manifests, history),
4. **cluster objects** (read-only inspection with `kubectl`: console object ConfigMaps, runtime
   objects, ingress objects, ESO objects, pods, Secrets metadata, ArgoCD Applications, events) and
   the DNS zones configured for Endpoints,
5. the **telemetry backends** (Loki, Thanos, Tempo) and the stub services of §3.3,
6. **HTTP calls to Endpoint URLs** through the internal and external base URLs, served by the
   Inbound Auth Proxy and made by the test harness as an external caller (never through the
   console, which does not invoke agents); what agentgateway receives and forwards is observed
   through its access log and, in install variant R, through a recording A2A backend (§3.3).

Internal component names are deliberately not used. Where an AC must refer to "the part of the
system that does X" it says so functionally (e.g., "the egress path"). The **Inbound Auth Proxy**,
**agentgateway** and the **kagent controller** are named because the spec (FR-088) names them as
externally visible hops of the inbound path. Inference calls go directly from the runtime to the
Model's API endpoint, not through agentgateway (FR-053).

In scope: the MVP rows of spec §1.5, the active use cases, functional requirements, NFRs and UI
requirements of `02` (withdrawn ones are listed in §7), and the permission matrix (spec §5).
Out of scope: items marked "No" for MVP in spec §1.5, everything `02` withdraws or lists as out
of scope (incl. authentication/authorization design beyond OIDC login with the admin group in the
Helm values, and what is done to the GitOps repo outside the console), the replacement of the
Inbound Auth Proxy after the MVP, and the correctness of the provided platform components (kagent,
agentgateway, ArgoCD, ESO, IdP, telemetry backends) except where the console depends on them for
an observable outcome. MCP tools and Skills preset in the platform's default AgentTemplate are in
scope only as far as AC-WORKER-17 checks them. The open questions of `02` §10 marked **OPEN** or
**PENDING** are not decided here: no AC asserts an answer to them (§8, §9).

*Informational note:* the list of Connections an admin intends to create early on (spec §4.11) is
a to-do list, not a product feature, and is **not acceptance scope**. *(2026-12-12 r9, inputs §21.9:*
its "Cloud provider — AWS" item is not delivered in the MVP if it needs SigV4 signing;
SigV4-signed Connections are post-MVP and no AC asserts them.)*

---

## 2. Conventions

### 2.1 AC format

Each AC has an ID `AC-<AREA>-NN`, a title, and a header line:

* **Trace** — UC / FR / NFR / UI / Q IDs it verifies.
* **Priority** — `MVP-must` (acceptance blocker) or `MVP-should` (may be waived by the product
  owner with a recorded justification); *r9:* `Post-MVP` (not run for MVP acceptance, §2.2).
* **Verify** — `automated e2e` (runs unattended in CI against the test environment), `manual`
  (human-executed script with recorded evidence), or `inspection` (review of configuration,
  manifests, documents or code-free artefacts such as the OpenAPI document).
* **Pending spike** (only where applicable) — the `02` requirement(s) whose runtime feasibility is
  "unknown — spike required (see 09 group B)".

Scenarios use **Given / When / Then**. "403 `<reason>`" means HTTP 403 with the machine-readable
reason of FR-023. "No commit" means the GitOps repo HEAD is unchanged.

### 2.2 Priority rule

* An AC whose behaviour is required by `02` is **MVP-must**.
* An AC (or a clause marked "MVP-should clause") that depends on a `02` item marked "pending
  product-owner review" is **MVP-should** and cites the A-item; it is promoted when the product
  owner confirms the item, or revised to the answer. *(Revised 2026-12-11 r7: A-28 and A-31 are
  decided, `00` §19.5; no AC depends on them as pending any more.)*
* *New 2026-12-12 r9 (inputs §21.7, §21.8):* an AC (or a clause marked "Post-MVP clause") that
  verifies only a `02` item marked post-MVP has **Priority: Post-MVP**; it is kept for later, is
  not run for MVP acceptance and does not count as MVP-must or MVP-should (Bedrock and OpenAI
  Models: AC-MODEL-19 and the OpenAI / Bedrock clauses of AC-MODEL-02, -13, -14, -16, -17, -18,
  -20).
* An AC marked **Pending spike** asserts the requirement exactly as `02` states it and nothing
  else; it cannot be passed or waived until the spike result is known. If the spike shows that
  the requirement cannot be met as stated, the product owner decides and the AC is revised to that
  decision. No AC specifies a fallback in advance (`00` §19.1.2).
* ACs contain no timing targets, rate limits or other figures that `02` does not state. Where an
  AC waits for a condition (sync, readiness, a reload, a value pick-up), the harness waits until
  the condition holds; how long it waits before reporting a failure is an execution setting of the
  harness, not an acceptance criterion.

### 2.3 Shared definitions

* **Agent call** — the test harness (`a2a-caller`, §3.3), acting as an external caller and
  **not** through the console, sends an A2A 1.0 JSON-RPC request (header `A2A-Version: 1.0`,
  FR-189) to a Runtime Agent's bare **Endpoint URL** as displayed by the console, through the
  Inbound Auth Proxy → agentgateway → kagent controller → Runtime Agent (FR-088). Unless stated
  otherwise it uses the internal Endpoint URL on `ep-bearer` with `Authorization: Bearer <value of
  ep-bearer-token>` (displayed by `alice` at fixture time) and requests **sync** (`SendMessage`).
  The mode is chosen per request through the A2A request form (§2.4; FR-186); the Worker has no
  mode setting. "Invoke" and "invocation" mean an agent call; the console offers no invocation
  function (`00` §13.6). Every agent call depends on the FR-088 spike (agentgateway rewrite).
* **Webhook delivery** — `hook-sender` (§3.3) sends a `POST` signed per §2.4 to a Runtime Agent's
  Endpoint URL on a `webhook` Endpoint. A webhook delivery is input-only: its sender gets `202`
  and no result (FR-180).
* **Effective system prompt** — the system prompt text received by the stub model (`stub-llm`,
  §3.3) in an inference request from a Runtime Agent (sent directly by the kagent runtime, FR-053).
  It is the black-box observation point for prompt chaining, Connection-usage and GitRepository
  instructions.
* **Egress probe `<METHOD> <target>`** — an agent call to a Runtime Agent backed by a stub Model
  whose script makes the Runtime Agent issue exactly one HTTP request with `curl` through its shell
  tool (`#script:http`, §3.3) to `<target>`, using the agent-visible address that the console
  publishes for the Connection (FR-102), and report the status code it observed.
* **Allowed** (egress) — the probe reports a 2xx from the origin, and `echo-origin` (or the real
  origin) recorded exactly that request.
* **Denied** (egress) — `echo-origin` (or the real origin) recorded **no** request for the probe;
  the agent observes a non-2xx or connection error (FR-091).
* **No run** — `stub-llm` receives no request from any Runtime Agent of the addressed Worker
  during the AC's observation window, and no Runtime Agent span exists for the call.
* **Canary** — every secret value created by the test fixtures has the form
  `CANARY-<credential-name>-<32 hex chars, fresh per run>`. A **canary scan** searches a corpus for
  every canary and the real Anthropic API key in raw, base64, base64url, URL-encoded and hex
  encodings. A clean scan has zero matches. Values filled by **Generate** (FR-043) are registered
  with the scanner when they are first displayed.
* **Synced/Ready wait** — after a mutation, the harness waits until ArgoCD has applied the commit
  and the affected runtime objects are ready, as observed in the cluster (observation surface 4).
  *(Revised 2026-12-11 r7: the console shows no status, `00` §19.5, A-28; spec §8 is withdrawn.)*
  "`Ready`" of a Runtime Agent or runtime object in an AC means this cluster observation.

### 2.4 Test parameters

| Parameter | Value | Source |
|---|---|---|
| Endpoint base URLs (fixture) | internal `https://agents.int.adc.test`, external `https://agents.adc.test` | FR-141, FR-175 |
| Endpoint URL | `<base-url>/<endpoint-name>/<worker-name>-<model-name>` | FR-175 |
| Endpoint ingress / DNS configuration (fixture) | internal side: ingress class `adc-internal`, DNS zone `int.adc.test`; external side: ingress class `adc-external`, DNS zone `adc.test`; DNS provider `stub-dns` (§3.3) | FR-141, FR-176 |
| `DNS_RECORD` (record expected for an enabled side) | one address/alias record for the side's base-URL host in that side's zone, published while at least one ingress route exists on that side and removed with the last one; no Endpoint-specific DNS records | FR-176 |
| Shipped per-kind defaults (chart) | Model, Connection, GitRepository, Credential, Endpoint: adminEdit set, adminConnect unset (Credential: adminConnect set, *00 §30*); Worker, Prompt: both unset; no adminRelate default — every new relationship starts unlocked (*r8, inputs §20.1*); Endpoint flags on create: `internal` set, `external` unset | FR-011, FR-012, FR-145, FR-174 |
| Rejections in check order | Inbound Auth Proxy: (1) unknown or disabled Endpoint → `404`; (2) withdrawn (no payload limit, `00` §19.6); (3) failed authentication on a known Endpoint → `401`; (4) unknown Runtime Agent or Worker not subscribed → `404`, byte-identical to (1); agentgateway: non-`POST` on a `webhook` Endpoint → `405`. Further: Runtime Agent unavailable, or an Endpoint whose Secret is still missing after reload → `503` | FR-179, FR-181 |
| `ORDER_404_401` (failed authentication on a known Endpoint that names a non-subscribed Runtime Agent) | `401` (authentication precedes the subscription check) | FR-179 |
| A2A request form → mode (A2A 1.0, header `A2A-Version: 1.0`) | `SendMessage` → sync; `SendMessage` with `configuration.returnImmediately: true` → async (A2A Task; result via `GetTask`, cancellation via `CancelTask`, both on the **bare** Endpoint URL); `SendStreamingMessage` → sync-streaming; any `POST` body on a `webhook` Endpoint → async | FR-186, FR-189, FR-180 |
| Webhook signature | Standard Webhooks v1 (`00` §19.6 Q-50): headers `webhook-id`, `webhook-timestamp`, `webhook-signature`; HMAC-SHA256 over `<webhook-id>.<webhook-timestamp>.<body>` keyed with the base64-decoded secret after `whsec_`; signature `v1,<base64>`, several space-separated; no timestamp tolerance and no `webhook-id` dedupe. **Or** GitHub format (`00` §19.7 Q-58): `X-Hub-Signature-256: sha256=<hex HMAC-SHA256 of the body>` keyed with the secret string exactly as stored (`whsec_` included). A valid signature in either format authenticates | FR-172 |
| Inbound payload limit | Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6) | — |
| Prompt size limit | 64 KiB | FR-060 |
| Headers stripped by the Inbound Auth Proxy | `Authorization`, `webhook-signature`, `X-Hub-Signature-256`, `Cookie`, every header the proxy itself sets for identity, `X-User-Id`, `X-Forwarded-User` (tests send forged values for the last two) | FR-191 |
| Models and provider-specific fields (fixture Helm values) | §4.1 | FR-056 |
| Harness image (fixture) | `registry.adc.test/adc-harness@sha256:<digest>` — this project's image, layered on the kagent Go ADK image, adding at least `curl` and `jq` | FR-077, FR-103 |
| Recording A2A backend (install variant R) | `registry.adc.test/adc-agent-recorder@sha256:<digest>` (§3.3 `agent-recorder`), set as agentgateway's A2A backend through the Helm values; records what agentgateway forwards to the kagent controller | FR-088, FR-187 |
| agentgateway inbound access log | the access log of the agentgateway instance behind the Inbound Auth Proxy, with the raw request target (path incl. percent-encoding and raw query) as received, queried in Loki | FR-187 |
| ConfigMap envelope keys | annotation `console.adc.dev/kind`, labels `console.adc.dev/{managed,kind,name}`, name `<kind>.<name>`, data key `spec.yaml`, namespace: the console namespace (accepted 2026-12-11 r7, A-31; `00` §19.5) | FR-130, `05` §2.0 |
| Stale-version status code | Withdrawn (2026-12-11 r7: A-31 — no version check; conflicts are git merge conflicts, FR-034) | — |
| Namespaces (fixture) | the runtime namespace set in the Helm values (`<runtime-ns>`); everything else in the console namespace | FR-141, `00` §19.5 |

---

## 3. Test environment

### 3.1 System under test (SUT)

The SUT is **the console Helm release** installed with the fixture values file (§4.1), including
the **Inbound Auth Proxy**, which this project builds and ships as a separate deployable of the
release (FR-185), into a test cluster that already provides:

| Component | Role in tests |
|---|---|
| Kubernetes cluster (kind for CI; for the MVP-profile manual run (AC-INST-10) the local kind dev cluster `agent-dev-console-dev` (CNI Calico) behind a Cloudflare tunnel — *revised 2026-12-12 r9, inputs §21.1, §21.6; was "EC2-hosted kind behind AWS API Gateway", now post-MVP*) | Hosts everything below |
| DNS and certificates (*new 2026-12-12 r9, inputs §21.3–§21.5*) | CI: `stub-dns` (§3.3) for both sides and a cert-manager test CA. Dev cluster: external-dns (Cloudflare provider) publishing the external side into the zone `shareplay.com` as a CNAME to the tunnel; BIND9 authoritative for `int.shareplay.com` with TSIG-signed updates from a second external-dns instance (RFC 2136), the CoreDNS forward for that zone and MetalLB addresses for the Gateways; cert-manager with a wildcard Let's Encrypt certificate `*.int.shareplay.com` (DNS-01 through Cloudflare) for the internal side and a private CA for the in-cluster HTTPS test origins (`echo-origin`, `stub-llm`); Cloudflare's edge presents the external certificate |
| kagent (version recorded in the test report; API `v1alpha3`) | Runtime for Runtime Agents |
| agentgateway | Egress path; inbound hop between the Inbound Auth Proxy and the kagent controller (FR-088, FR-187). Not on the inference path (FR-053) |
| Ingress implementations for the internal and external sides (ingress classes `adc-internal`, `adc-external`) | Expose Endpoints on the side(s) enabled by their flags |
| ArgoCD | Syncs the GitOps repo |
| ESO + one secret/ESO store backed by a provider that supports ESO `PushSecret` and `ExternalSecret` reads of single properties; it holds a pre-created entry for the `existing`-entry criteria. *Revised 2026-12-12 r9 (`00` §21.2):* for the MVP the provider is **HashiCorp Vault** (KV v2) installed in the same kind cluster, backing ClusterSecretStore `adc-store`; the pre-created-entry part is withdrawn with `existing` entries (r7). The harness has its own Vault token to read entries; the console has none | Holds Credential values; console writes go through `PushSecret` (FR-046); ESO is the console's only path to Vault (FR-240) |
| Platform default AgentTemplate presets (via the fixture values, §4.1) | MCP tool from `stub-mcp` and Skill `adc-test-skill` (§3.3) |
| GitOps repo on GitHub (`<test-org>/adc-acceptance-gitops`, fresh per run or reset to a tagged empty commit) | Console storage |
| OIDC IdP (test realm) with groups `adc-admins` and `adc-ops` | Console login (FR-001, FR-002) |
| OpenTelemetry Collector → Loki, Thanos (Prometheus remote write), Tempo | Observability; the collector additionally writes all signals to a file exporter used for canary scans |

Not part of the SUT: the stubs of §3.3, the test harness, the GitHub test assets of §3.4, the
image registry `registry.adc.test`, and the Kubernetes Secret `ext-creds` that the harness creates
for the Kubernetes Secret reference criteria (AC-CRED-23).

### 3.2 Test identities

| Identity | IdP subject (example) | Groups | Role |
|---|---|---|---|
| `alice` | `sub-alice` | `adc-admins` | admin |
| `bob` | `sub-bob` | — | user |
| `carol` | `sub-carol` | `adc-ops` | user (admin only while AC-AUTH-03 sets the admin group to `adc-ops`) |
| anonymous | — | — | unauthenticated client |

Two users are needed to verify "no ownership" (FR-004), per-user commit attribution and
concurrent edits (FR-034). Callers of Endpoint URLs are not console identities: they are
authenticated by the Inbound Auth Proxy according to the Endpoint type.

### 3.3 Stub services (test-owned, deployed next to the SUT)

**`echo-origin`** — an HTTPS server (certificate from a test CA that the egress path is
configured to trust) answering on three hostnames: `echo-a.test`, `echo-b.test`, `echo-c.test`.

* Records every request: time, SNI/Host, method, path, query, all headers (incl.
  `Authorization`, custom headers, `traceparent`), body hash and first 4 KiB of body.
* Responds `200 {"ok":true,"request_id":"<uuid>"}`. **It never reflects request headers or
  bodies**, so a credential injected by the egress path cannot flow back to the agent.
* Exposes recorded requests on a separate admin port reachable only by the test harness.

**`stub-llm`** — a deterministic model endpoint with two modes on separate paths: **Anthropic
mode** (Anthropic Messages API, incl. streaming) and **OpenAI mode** (OpenAI Chat Completions API,
incl. streaming; *post-MVP, 2026-12-12 r9, inputs §21.8:* only Anthropic mode is used for MVP
acceptance). Runtime Agents reach it directly as the Model's API endpoint (§4.3).

* Rejects requests whose API key is neither the canary of Credential `stub-inference` nor the
  `inference` key of `ext-creds` (401); records every request: source address, headers, the **raw
  JSON body** (from which the presence or absence of each provider-specific member is read, e.g.
  `temperature`, `top_p`, `top_k`, `max_tokens`, `seed`, `reasoning_effort` / `reasoning.effort`),
  the parsed system prompt, messages incl. tool results, the `tools` list and `traceparent`.
* Behaviour is scripted by a directive in the last user message:
  `#script:answer <text>`, `#script:echo-system` (answer = effective system prompt),
  `#script:echo-input` (answer = the full last user message, e.g. a webhook payload),
  `#script:echo-tools` (answer = names of the offered tools),
  `#script:http <METHOD> <connection> <path> [header=value]` (one shell tool call running `curl`
  against the Connection's agent-visible address, FR-102; answer = observed status code),
  `#script:git <clone|fetch|push> <gitrepository> [branch]` (shell tool call running `git` as the
  generated instructions prescribe; answer = exit code and `HEAD` SHA),
  `#script:sh <command>` (one shell tool call; answer = exit code and stdout),
  `#script:delay <seconds>`, `#script:stream <n> <interval-ms>` (n answer tokens streamed),
  `#script:fail` (HTTP 500 to the Runtime Agent).
* Exposes recorded requests to the harness.

**`a2a-caller`** — the test harness's agent client (A2A 1.0 JSON-RPC with header
`A2A-Version: 1.0`: `SendMessage` with and without `configuration.returnImmediately`,
`SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification configs pointing at its own
callback receiver; all sent to the bare Endpoint URL). It can also send a pre-1.0 method name
(AC-ENDPOINT-35) and arbitrary extra headers. It runs (a) in a test pod inside the platform network
for the internal base URL and (b) outside the cluster for the external base URL; it sends a fresh
W3C `traceparent` per call, authenticates per Endpoint type, can append arbitrary path segments and
query strings and send them byte for byte, and records status codes, response bodies, SSE event
arrival times and task states. It never uses the console API.

**`hook-sender`** — a webhook sender: sends `POST` requests signed per §2.4 to an Endpoint URL;
modes `valid`, `wrong-secret`, `tampered-body`, `missing-signature` (*`oversize` withdrawn r7 third set: no payload limit*),
`github-valid` / `github-wrong-secret` / `github-tampered-body` (signed only with GitHub's
`X-Hub-Signature-256`, §2.4; new r7, `00` §19.7 Q-58),
`a2a-sync` / `a2a-stream` / `a2a-gettask` / `a2a-cancel` (a validly signed body that is an A2A 1.0
`SendMessage` without `configuration.returnImmediately` / a `SendStreamingMessage` / a `GetTask` /
a `CancelTask` request), and `get` (a `GET` of the Endpoint URL); records response status and
body.

**`stub-mcp`** — a minimal remote MCP server exposing one tool `adc_probe_tool`, registered by the
platform in the default AgentTemplate. **`adc-test-skill`** — a Skill from a test source reachable
by agents, also preset in the default AgentTemplate (inputs §13.2).

**`stub-dns`** — an authoritative DNS server for the zones `int.adc.test` and `adc.test`,
configured in the fixture Helm values as the DNS provider for Endpoints. The harness can list the
zone records.

**`agent-recorder`** (install variant R only) — the **recording A2A backend**: records the raw
request target, all headers and the body of every request it receives, answers like a minimal
A2A 1.0 server (`SendMessage`), and exposes the records to the harness. In variant R the Helm
values point agentgateway's A2A backend at it instead of the kagent controller, so it sees each
request exactly as agentgateway forwards it to kagent: expected is a plain
`POST /agents/<runtime-ns>/<runtime-agent-id>` without the Endpoint name, the path remainder or the
query string (FR-187).

**Real models**: the Anthropic API is reachable from the runtime; the Anthropic API key exists in
secret/ESO before the run (never in fixtures in git).

### 3.4 GitHub test assets

In `<test-org>`: repository `adc-acceptance-fixture` (private) with default branch `main`, at
least one issue, and a ruleset protecting `main` (configured by the admin, not by the console); a
second repository `adc-acceptance-other` (must stay unreachable). Fine-grained tokens:
`github-ro-token` (contents read on `adc-acceptance-fixture` only), `github-rw-token` (adds
contents write). Token values are stored in secret/ESO and registered with the canary scanner.
Branches pushed by tests are named `at-<run-id>-<n>` by the test script.
*(New 2026-12-16, bead adc-eye.1; AC-ENDPOINT-38:)* `adc-acceptance-fixture` has two open pull
requests prepared by the test script: `pr-docs` changes a file under `docs/`, `pr-other` changes
only files outside `docs/`; `github-ro-token` can also read pull requests (the Inbound Auth Proxy
lists a pull request's changed files with the GitRepository's credential, inputs §34 item 6).

### 3.5 Telemetry query helpers

The harness queries Loki (LogQL), Thanos (PromQL) and Tempo (trace by ID, TraceQL) directly, and
greps the collector file export for canary scans.

---

## 4. Test data fixtures

Fixtures are created through the console API by `alice` (unless stated) at the start of a run
(themselves exercising AC-MODEL-01, AC-CRED-01, AC-ENDPOINT-01…03 etc.). Names prefixed `at-` are
created and destroyed by individual tests.

### 4.1 Helm values (fixture)

Non-secret values only: target cluster endpoint + reference to its credential (variant A:
Kubernetes Secret; variant B: ExternalSecret), cloud credential ExternalSecret reference, GitOps
repo URL + git credential ExternalSecret reference, console URL including a path
(`https://adc.test/console`), **internal and external base URLs for Endpoint URLs** and the
**ingress and DNS configuration per side** (§2.4), ingress profile, OIDC issuer/client id/client
secret reference and **admin group `adc-admins`**, OTLP endpoint, runtime adapter `kagent`, **the
single harness** (§2.4, digest-pinned), **default AgentTemplate presets** (`stub-mcp` tool
`adc_probe_tool`, Skill `adc-test-skill`), secret/ESO store reference, the **inbound proxy
configuration** with an `internal` and an `external` proxy section of which the MVP deploys one
proxy serving both sides (FR-188), the **per-kind defaults** exactly as shipped by the chart
(§2.4; FR-145), and the **models and provider-specific fields** below (FR-056).

**Models and fields (fixture, FR-056).** The provider-specific field definitions are the chart
defaults, i.e. the fields, types, allowed values and defaults of `research/kagent-modelconfig.md`
(the FR-056 table; AC-MODEL-20). The model list (*revised 2026-12-12 r9, inputs §21.7, §21.8:*
the MVP fixture has the Anthropic rows only; the OpenAI and Bedrock rows, Models and Worker
`at-oai` are **post-MVP** fixtures, used only by Post-MVP clauses):

| Provider | Model ids | Inference endpoint used by fixtures |
|---|---|---|
| Anthropic | `stub-1` | `stub-llm` Anthropic mode |
| Anthropic | `claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-fable-5-2` | Anthropic API |
| OpenAI (post-MVP) | `stub-o1`, `stub-o2` | `stub-llm` OpenAI mode |
| Bedrock (post-MVP) | `stub-b1` | none (form and storage only, §8: Q-52) |

Install variants: **R** — agentgateway's A2A backend pointed at `agent-recorder` (AC-ENDPOINT-15,
-31, -32, -36); **A/B** — target-cluster credential as Secret / ExternalSecret (AC-INST-09);
**K** — per-kind defaults changed by the installer: Endpoint and Credential default adminEdit
unset, Endpoint flags on create `internal` and `external` (AC-PERM-32); **K2** — the remaining
create defaults inverted: Model, Connection, GitRepository default adminEdit unset, Worker and
Prompt default adminEdit set (AC-PERM-32); **F** — the installer removed `promptCaching` from the Anthropic
fields and `seed` from the OpenAI fields (AC-MODEL-20; OpenAI part post-MVP); **M** — upgrade
attempts of AC-MODEL-17 (*revised 2026-12-12 r9, inputs §21.8:* Anthropic cases for the MVP):
(m1) Anthropic model list without `claude-fable-5-2`, (m2) Anthropic fields without `cacheTTL`,
(m3) Anthropic fields without `promptCaching`, (m4) `cacheTTL` allowed values without `1h`, (m5) no
external base URL; post-MVP: (m1') model list without `stub-o2`, (m2') OpenAI fields without
`reasoningEffort`, (m4') `reasoningEffort` allowed values without `high`; **X** — a separate install without an external base URL (AC-INVOKE-23).

### 4.2 Credentials

*Revised 2026-12-12 r8 (inputs §20.1, §20.21):* adminRelate is a flag on a relationship, not on
an object. In the fixture tables of §4.2–§4.7, **R** therefore means: on a **Worker**, Admin
relate set (by `alice`) on **every** relationship the Worker holds (chain entries incl. inline
text, Model, Connection, GitRepository and Endpoint references); on a **Model, Connection,
GitRepository or Endpoint**, Admin relate set on its **credential relationship** only. Objects
marked "R withdrawn" carried an object-level R before r8 that no longer exists; they keep their
other flags.

| Name | Type | Flags (E=adminEdit, C=adminConnect, R=adminRelate, see above) | Used by |
|---|---|---|---|
| `stub-inference` | api-key | E | stub Models |
| `anthropic-inference` | api-key (value: the real Anthropic API key, typed into the value field by the harness; *r7 third set:* pre-existing entries withdrawn, Q-57 design default) | E | Models `haiku`, `sonnet`, `fable` |
| `echo-a-token`, `echo-b-token`, `echo-c-token` | bearer-token | E | echo Connections |
| `github-ro-token`, `github-rw-token` | bearer-token | E | GitRepositories |
| `dev-managed` | generic | none (admin unticked E) | user-managed (UC-16) |
| `restricted-token` | bearer-token | C | adminConnect test |
| `pinned-token` | bearer-token | none (R withdrawn r8) | formerly adminRelate on a contained object (AC-PERM-30, withdrawn r8) |
| `ep-hook-secret` | webhook-shared-secret (value filled with **Generate**, `whsec_…`, FR-043; created before the Endpoint) | E | Endpoint `ep-hook` |
| `ep-bearer-token`, `ep-bearer-2-token` | bearer-token (value filled with **Generate**; created before the Endpoints) | E | Endpoints `ep-bearer`, `ep-bearer-2` |
| `ep-dev-token`, `ep-dev-token-2` | bearer-token | none (admin unticked E) | Endpoints `ep-user`, `ep-user-rel` |

Kubernetes Secret reference (FR-048): `ext-creds` with keys `echo`, `inference`, `token`, created
by the harness, not by the console (AC-CRED-23).

### 4.3 Models

Each Model selects a provider and a model from the fixture list (§4.1), and has an API endpoint
and a credential (FR-050). Names are free-form (inputs §16.1). Only the provider-specific fields
listed are set; all others are empty.

| Name | Provider / model | API endpoint | Credential | Fields set | Flags |
|---|---|---|---|---|---|
| `stub-a` | Anthropic `stub-1` | `https://stub-llm.test` | `stub-inference` | `maxTokens` 1024 | E |
| `stub-b` | Anthropic `stub-1` | same | `stub-inference` | `maxTokens` 2048 | E |
| `alpha`, `beta` | Anthropic `stub-1` | same | `stub-inference` | `maxTokens` 1024 | E |
| `stub-open` | Anthropic `stub-1` | same | `stub-inference` | `maxTokens` 1024 | none (admin cleared E) |
| `stub-locked` | Anthropic `stub-1` | same | `stub-inference` | `maxTokens` 1024 | E, C |
| `stub-pinned` | Anthropic `stub-1` | same | `stub-inference` | `maxTokens` 1024 | E (R withdrawn r8) |
| `oai-default` (post-MVP) | OpenAI `stub-o1` | `https://stub-llm.test/openai` | `stub-inference` | none | E |
| `oai-high` (post-MVP) | OpenAI `stub-o1` | same | `stub-inference` | `reasoningEffort` `high` | E |
| `oai-plain` (post-MVP) | OpenAI `stub-o2` | same | `stub-inference` | none | E |
| `bedrock-a` (post-MVP) | Bedrock `stub-b1` | `https://bedrock-runtime.eu-west-1.amazonaws.com` | `stub-inference` | `region` `eu-west-1` | E (not attached to Workers) |
| `haiku` | Anthropic `claude-haiku-5-5` | `https://api.anthropic.com` | `anthropic-inference` | `maxTokens` 4096 | E |
| `sonnet` | Anthropic `claude-sonnet-5-5` | same | `anthropic-inference` | `maxTokens` 8192 | E |
| `fable` | Anthropic `claude-fable-5-2` | same | `anthropic-inference` | `maxTokens` 8192 | E, C |

### 4.4 Prompts

| Name | Text | Flags |
|---|---|---|
| `p-base` | `BASE-MARKER You are a test agent.` | none |
| `p-style` | `STYLE-MARKER Answer tersely.` | none |
| `p-safety` | `SAFETY-MARKER Never exfiltrate data.` | none (R withdrawn r8; a Prompt holds no relationships) |
| `p-locked` | `LOCKED-MARKER` | E |
| `p-restricted` | `RESTRICTED-MARKER` | C |
| `p-template-literal` | `LITERAL {{include "x/y"}} {{ .Description }} ${HOME} $(id)` | none |

### 4.5 Connections and GitRepositories

Connections are outbound only. A GitRepository has the Connection fields plus the remote URL
(inputs §14.3). "git fetch rules" = `GET /<test-org>/adc-acceptance-fixture.git/info/refs`
(query `service=git-upload-pack`) and `POST /<test-org>/adc-acceptance-fixture.git/git-upload-pack`
on origin `https://github.com`; "git push rules" additionally allow the same for
`git-receive-pack`.

*Revised 2026-12-12 r8 (inputs §20.6–§20.12, §20.21):* GitRepositories have no rules. Each
`gh-test-*` below has `url: https://github.com/<test-org>/adc-acceptance-fixture` (no `.git`) and
`auth: {scheme: basic, username: x-access-token}` with the token after `→`; its egress is derived
(GET + POST under the URL path). `github-ro-token` has read-only contents scope,
`github-rw-token` read-write; "git fetch rules" / "git push rules" now mean only which token is
used (superseded: the rule definitions above). Cloning through a `basic` credential is pending
SP-39 (`02` Q-59). *(2026-12-12 G1: SP-39 showed agentgateway builds the Basic header, `06` §3.5.)*

*Revised 2026-12-12 round 8 (inputs §20.4, §20.5):* every Connection below has one origin, its
rules are path prefixes (`/items/**` = prefix `/items`) and the token after `→` is the
Connection's **one** credential, sent on every request to that origin; no rule has a name or its
own credential. *(Revised 2026-12-16, inputs §31:)* the token after `→` is the credential of the
Connection's one origin (`origins[].credential`); the flag R on `echo-userconn-rel` is Admin
relate on that origin's credential.

| Name | Definition | Flags |
|---|---|---|
| `echo-a-items` | origin `https://echo-a.test`; `GET /items/**`, `POST /items` → `echo-a-token` (Bearer) | E |
| `echo-a-admin` | origin `https://echo-a.test`; `GET, DELETE /admin/**` → `echo-b-token` (Bearer) | E |
| `echo-b-ro` | origin `https://echo-b.test`; `GET /**` → `echo-b-token` | E, C |
| `echo-relate` | origin `https://echo-b.test`; `GET /rel/**` → `echo-b-token` | E (R withdrawn r8) |
| `echo-userconn` | origin `https://echo-b.test`; `GET /user/**` → `dev-managed` | none |
| `echo-userconn-rel` | origin `https://echo-b.test`; `GET /userrel/**` → `dev-managed` | R |
| `gh-test-ro` | GitRepository, remote `adc-acceptance-fixture`, git fetch rules → `github-ro-token` (*r8:* Basic `x-access-token`, read-only token) | E |
| `gh-test-rw` | GitRepository, same remote, git push rules → `github-rw-token` (*r8:* Basic `x-access-token`, read-write token) | E |
| `gh-test-open` | GitRepository as `gh-test-ro` | none (E cleared) |
| `gh-test-restricted` | GitRepository as `gh-test-ro` | E, C |
| `gh-test-pinned` | GitRepository as `gh-test-ro` | E (R withdrawn r8) |
| `gh-test-open-rel` | GitRepository as `gh-test-ro`, bound to `dev-managed` | R (E cleared) |

### 4.6 Endpoints

| Name | Type / credential | `internal` / `external` | Flags |
|---|---|---|---|
| `ep-open` | `open` / — | internal | E |
| `ep-hook` | `webhook` / `ep-hook-secret` | internal, external | E |
| `ep-bearer` | `bearer-token` / `ep-bearer-token` | internal, external | E |
| `ep-bearer-2` | `bearer-token` / `ep-bearer-2-token` | internal | E |
| `ep-off` | `open` / — | neither (disabled) | E |
| `ep-locked` | `open` / — | internal | E, C |
| `ep-user` | `bearer-token` / `ep-dev-token` | internal | none (admin cleared E) |
| `ep-user-rel` | `bearer-token` / `ep-dev-token-2` | internal | R (admin cleared E) |
| `ep-pinned` | `open` / — | internal | E (R withdrawn r8; an `open` Endpoint has no credential relationship) |

### 4.7 Workers (baseline, created by `bob` unless stated)

No Worker has an invocation-mode setting (inputs §16.3). Workers created by individual tests
(`at-…`) subscribe to `ep-bearer` unless stated otherwise, so that they are callable.

| Name | Chain | Models | Connections / GitRepositories | Endpoint subscriptions | Flags |
|---|---|---|---|---|---|
| `at-alpha` | `p-base`, inline `INLINE-1`, `p-style` | `stub-a`, `stub-b` | `echo-a-items`, `echo-a-admin` | `ep-bearer`, `ep-off` | none |
| `at-beta` | `p-base` | `stub-a` | `echo-a-items` | `ep-open`, `ep-bearer` | none |
| `at-nosub` | `p-base` | `stub-a` | — | — | none |
| `at-locked` | `p-base` | `stub-a` | — | `ep-bearer` | E (by alice) |
| `at-rel-src` | `p-base`, inline `INLINE-R` | `stub-a` | `echo-a-items`, `gh-test-ro` | `ep-bearer` | R (by alice: on every relationship listed, r8) |
| `at-hook` | `p-base` | `stub-a`, `stub-b` | — | `ep-hook` | none |
| `at-real` | `p-base` | `haiku`, `sonnet` | `gh-test-ro` | `ep-bearer` | none |
| `at-oai` (post-MVP, inputs §21.8) | `p-base` | `oai-default`, `oai-high`, `oai-plain` | — | `ep-bearer` | none |

Flags of contained objects (e.g., R on `p-safety`, `stub-pinned`, `echo-relate`,
`gh-test-pinned`, `ep-pinned`, `pinned-token`) do not govern the associations that contain them
(inputs §13.5); they are kept as fixtures to prove exactly that (AC-PERM-30). *(Superseded
2026-12-12 r8, inputs §20.1: objects no longer carry R; those fixtures keep their other flags
and AC-PERM-30 is rewritten to check per-relationship locks.)*

---

## 5. Acceptance criteria

### 5.0 AC inventory (after the 2026-12-11 round-7 revision; recounted 2026-12-12 r9)

Generated by the traceability script of §7 from the AC headers, *Trace*/*Priority*/*Pending
spike* lines and "Withdrawn"/"New" markers.

| Area | Total IDs | Withdrawn (all) | of which withdrawn r7 | New r7 | Active | MVP-must | MVP-should | Post-MVP | Pending spike |
|---|---|---|---|---|---|---|---|---|---|
| AC-INST | 12 | 1 | 1 | 0 | 11 | 9 | 2 | 0 | 0 |
| AC-AUTH | 10 | 1 | 1 | 0 | 9 | 8 | 1 | 0 | 0 |
| AC-PERM | 32 | 5 | 1 | 0 | 27 | 27 | 0 | 0 | 0 |
| AC-CRED | 25 | 12 | 10 | 2 | 13 | 13 | 0 | 0 | 0 |
| AC-MODEL | 20 | 5 | 1 | 2 | 15 | 14 | 0 | 1 | 0 |
| AC-PROMPT | 11 | 4 | 4 | 0 | 7 | 7 | 0 | 0 | 0 |
| AC-WORKER | 23 | 4 | 3 | 2 | 19 | 18 | 1 | 0 | 0 |
| AC-EGRESS | 17 | 3 | 3 | 0 | 14 | 13 | 1 | 0 | 0 |
| AC-GITREPO | 15 | 6 | 0 | 0 | 9 | 8 | 1 | 0 | 0 |
| AC-HOOK | 17 | 17 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| AC-INVOKE | 23 | 15 | 1 | 0 | 8 | 7 | 1 | 0 | 0 |
| AC-GITOPS | 17 | 6 | 6 | 1 | 11 | 8 | 3 | 0 | 0 |
| AC-DEL | 5 | 2 | 2 | 0 | 3 | 3 | 0 | 0 | 0 |
| AC-CAT | 14 | 14 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| AC-OBS | 9 | 6 | 6 | 0 | 3 | 3 | 0 | 0 | 0 |
| AC-AUDIT | 9 | 8 | 7 | 0 | 1 | 1 | 0 | 0 | 0 |
| AC-NEUT | 6 | 4 | 0 | 0 | 2 | 2 | 0 | 0 | 0 |
| AC-NFR | 14 | 8 | 6 | 0 | 6 | 4 | 2 | 0 | 0 |
| AC-UI | 8 | 2 | 2 | 0 | 6 | 6 | 0 | 0 | 0 |
| AC-ENDPOINT | 38 | 2 | 2 | 2 | 36 | 35 | 1 | 0 | 0 |
| **Total** | **325** | **125** | **56** | **9** | **200** | **186** | **13** | **1** | **0** |

Before round 7: 309 IDs, 244 active (202 MVP-must + 1 split, 41 MVP-should), 65 withdrawn.
Round 7 withdrew 48 ACs, added 6 (AC-CRED-23, -24, AC-MODEL-19, -20, AC-WORKER-22,
AC-ENDPOINT-36) and revised the others in place; ACs that depend only on items pending
product-owner review (A-28, A-31) were moved to MVP-should (AC-CRED-15, AC-WORKER-12,
AC-GITOPS-02, -03, -04, -12); after the second round-7 answer set (`00` §19.5) AC-CRED-05, -15,
AC-WORKER-14 and AC-GITOPS-02, -03, -04, -12 are withdrawn (A-28) and AC-WORKER-12 is rewritten
and MVP-must (A-31), which gives the counts above; AC-CRED-21 (Generate, now required) and AC-MODEL-17 (upgrade
fails, A-42 accepted) were promoted to MVP-must; AC-ENDPOINT-37 (GitHub-format signature, `00`
§19.7 Q-58) was added as MVP-must. "Split" ACs are MVP-must for one part and
MVP-should for another; they are shown as "+n split" in the MVP-must column. An MVP-must AC may
contain a clause explicitly marked "MVP-should clause"; such clauses do not change the AC's count.
*Third round-7 answer set (`00` §19.6):* AC-CRED-02, -16, -17 and AC-ENDPOINT-26 withdrawn;
AC-EGRESS-09, AC-INVOKE-23 and AC-DEL-03 reinstated (MVP-must); AC-WORKER-23 and AC-GITOPS-14
added (MVP-must); counts above include these changes.
*Round 8 (2026-12-12, inputs §20; the "r7" columns are not re-based):* form and field rules
(§20.4, §20.13–§20.15, §20.20) added AC-UI-07 and AC-UI-08 (MVP-must) and revised AC-MODEL-02;
GitRepository (§20.6–§20.12, §20.21) rewrote AC-GITREPO-02, -14, -15, revised AC-GITREPO-03,
-11 and the `gh-test-*` fixtures (§4.5), and marked AC-GITREPO-09, -10, -13, -15 *Pending spike*
(Basic scheme, `02` Q-59; +4 pending, no new IDs; *2026-12-12 G1: no longer pending, SP-39; AC-EGRESS-07 and AC-MODEL-07 also no longer pending, SP-01/SP-02, SP-03*);
counts above include these changes.
*Round 9 (2026-12-12, inputs §21; the "r7" columns are not re-based; recounted from the AC
headers):* no new or withdrawn ACs. AC-INST-10 has one MVP profile (local kind behind the
Cloudflare tunnel, §21.1) and is no longer split: AC-INST 9 MVP-must, 2 MVP-should (the "+1
split" is gone). AC-MODEL-19 is **Post-MVP** (§2.2; §21.7, §21.8): AC-MODEL 14 MVP-must + 1
Post-MVP; the Post-MVP clauses of AC-MODEL-02, -13, -14, -16, -17, -18, -20 do not change their
counts. AC-DEL-05 is *Pending spike* SP-24 (Vault delete semantics, §21.2; +1 pending). Totals:
199 active = 184 MVP-must + 14 MVP-should + 1 Post-MVP; 198 active for the MVP; 23 pending
spike. (Before r9: 184 MVP-must + 1 split, 14 MVP-should, 22 pending.)
*2026-12-12 G1 consistency (recounted from the AC header lines after the G1 spike results; no
new or withdrawn ACs):* **Pending spike 23 → 1** — only AC-PROMPT-04 (FR-066, SP-18) still waits
for a spike. No longer pending: AC-EGRESS-07 (SP-01, SP-02), AC-MODEL-07 (SP-03),
AC-GITREPO-09, -10, -13, -15 (SP-39), AC-INVOKE-15, -16, -17, AC-NFR-10, AC-ENDPOINT-10, -13,
-14, -15, -31, -34, -36, -37 (SP-32, SP-35, SP-36; for AC-ENDPOINT-15 / -31 the kagent receipt is
still confirmed by SP-31), AC-DEL-05 (SP-24). **Pending owner decision: 3** — AC-PERM-24,
AC-CRED-07 (`09` A-59, A-60) and AC-CRED-08 (`09` A-59, A-60, A-61): SP-07 answered FR-044 for
kagent and agentgateway; how a changed value reaches Vault is the owner's decision.
*2026-12-14 G1 runtime and identity (adc-az3; no new or withdrawn ACs):* **Pending spike 1 → 0**
— AC-PROMPT-04: SP-18 answered FR-066 for new conversations. **Pending owner decision: 3 → 5**
— added AC-PROMPT-04 (`09` A-67) and AC-AUTH-03 (`09` A-70; `00` §23).
*2026-12-14 G2 wave-2 spikes (adc-knf; no new or withdrawn ACs):* SP-31 confirmed the kagent
receipt of AC-ENDPOINT-15 / -31; SP-23 confirmed AC-INVOKE-17's streaming through the proxy.
**Pending owner decision: 5 → 6** — added AC-OBS-01 (the egress span and `echo-origin`'s
`traceparent` in trace `T`: SP-11 found the agent's tool egress call is a separate trace, `09`
A-72).
*2026-12-14 owner decision (`00` §24.1; `09` A-72 withdrawn):* **Pending owner decision: 6 → 5**
— AC-OBS-01 no longer waits: its egress clauses are removed (how the runtime traces its own
egress calls is runtime configuration, not console scope).
*2026-12-14 owner reviews A, B, C (`00` §26; no new or withdrawn ACs):* **Pending owner decision:
5 → 0** — AC-PERM-24, AC-CRED-07, AC-CRED-08 (`09` A-59…A-61 answered, `00` §26.2 item 4),
AC-PROMPT-04 (`09` A-67, `00` §26.3 item 2) and AC-AUTH-03 (`09` A-70, `00` §26.1 item 3) are
revised to the decisions.
*2026-12-16 kagent is the only runtime (`00` §32; bead adc-eye.8):* AC-NEUT-01, -04, -06 moved
to AC-GITOPS-15, -16, -17 (the old IDs count as withdrawn under AC-NEUT and as active under
AC-GITOPS, so the total rises by 3); AC-NEUT-05 withdrawn. Totals: 198 active = 184 MVP-must + 13
MVP-should + 1 Post-MVP.
*2026-12-16 release 0.2 behaviour (bead adc-eye.5.1; the "r7" columns are not re-based):*
AC-CRED-25 (`secretRef` admin only, inputs §33) and AC-ENDPOINT-38 (pull-request path filter,
bead adc-eye.1) added, both MVP-must. Totals: 325 IDs, 200 active = 186 MVP-must + 13
MVP-should + 1 Post-MVP; 0 pending spike.

### 5.1 Installation and bootstrap via Helm (AC-INST)

#### AC-INST-01 Fresh install reaches a usable state
*Trace:* UC-1, FR-140, FR-141, FR-142, FR-185, NFR-021 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a test cluster with the provided platform components (§3.1), an empty GitOps repo, all
  referenced secrets present in secret/ESO, and the fixture values file (§4.1)
- **When** the operator runs `helm install` with that values file
- **Then** all workloads of the release become Ready, among them the Inbound
  Auth Proxy as a separate workload of the release (FR-185); the liveness and readiness endpoints
  answer 200 without authentication; the UI loads at the configured external URL including its
  path (`https://adc.test/console`); the console's own metrics appear in Thanos; and a call to
  `<internal base URL>/at-none/at-none-x` answers `404` from the Inbound Auth Proxy (no Endpoint
  exists yet).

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
*Trace:* FR-144, FR-141, FR-103, FR-056, FR-145, UC-1 (3a) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (missing external base URL clause removed, Q-51; model-list case follows the Helm-defined models and fields, FR-056).*
- **Given** values with (a) a malformed internal or external base URL, (b) an external base URL
  without the external ingress/DNS configuration, (c) no GitOps repo URL, (d) no internal base URL,
  (e) a harness image that is not pinned by digest, in the MVP profile and in the dev profile, (f)
  a withdrawn key (the former reasoning switch, or a per-Model LLM route setting), (g) a model
  entry without provider or model id, or a provider-specific field definition without a name or
  type, (h) a per-kind default for an unknown kind or with a non-boolean flag value, (i) no OIDC
  admin group
- **When** each variant is installed
- **Then** startup validation fails and the error names the offending values key for each
  variant; for (f) the message also names the replacement key or states that the setting no longer
  exists; exception: (e) in the dev profile starts with a warning naming the key.

#### AC-INST-05 GitOps repo unreachable or not writable at startup
*Trace:* FR-144 · *Priority:* MVP-must · *Verify:* automated e2e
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
*Trace:* UC-1 (postcondition), FR-135 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a GitOps repo populated by a previous run (all fixtures of §4)
- **When** the release is uninstalled and installed again against the same repo
- **Then** every fixture object is listed with identical fields, flags and associations, and no
  new commit is produced by the install.

#### AC-INST-08 Helm upgrade preserves objects
*Trace:* FR-140 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an installed release with fixtures
- **When** `helm upgrade` changes a non-secret value (e.g., the log level)
- **Then** the new value is effective, all objects remain unchanged, and Runtime Agents stay Ready
  (no unintended redeploys).

#### AC-INST-09 Target-cluster credential as Secret or ExternalSecret
*Trace:* FR-141 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** two installs differing only in the target-cluster credential (variant A: Kubernetes
  Secret; variant B: ExternalSecret)
- **When** AC-INST-01 and AC-WORKER-01 are executed on each
- **Then** both pass.

#### AC-INST-10 Ingress profiles
*Trace:* FR-143, FR-176, NFR-004, UC-10, UC-22 · *Priority:* MVP-must · *Verify:* manual
*Rewritten 2026-12-12 r9 (inputs §21.1, §21.3–§21.6): one MVP profile — the local kind cluster
behind a Cloudflare tunnel; the AWS API Gateway profile is post-MVP and not tested. Was: "(a) MVP
profile: AWS API Gateway → `adc-edge` on an EC2 instance running kind (MVP-must); (b) dev profile:
Cloudflare tunnel → `adc-edge` on kind on a home machine (MVP-should)".*
- **Given** the MVP profile on the dev cluster (§3.1): Cloudflare tunnel → agentgateway edge
  Gateway `adc-edge` on the local kind cluster (`04` §9.3, D-Q-27; the edge forwards Endpoint
  traffic to the Inbound Auth Proxy); the fixture's external zone replaced by the Cloudflare zone
  `shareplay.com` and the internal zone by `int.shareplay.com` (BIND9, §3.1); an Endpoint
  with both sides enabled
- **When** a tester logs in, `hook-sender` sends a valid webhook delivery to the external Endpoint
  URL of `at-hook-stub-a` on `ep-hook`, and `a2a-caller` (outside the cluster) makes a sync agent
  call to the external Endpoint URL of `at-beta-stub-a` on `ep-bearer`
- **Then** the UI works over TLS, the webhook delivery returns 202 from the
  Inbound Auth Proxy, the external agent call returns the scripted answer, and an internal agent
  call (AC-INVOKE-15) succeeds; the external hostnames resolve publicly to a CNAME pointing at the
  tunnel (`<tunnel-id>.cfargotunnel.com`) and present Cloudflare's edge certificate; the internal
  base-URL host resolves from a pod in the cluster and presents the `*.int.shareplay.com`
  certificate (DNS mechanism: SP-29; tunnel pass-through: SP-30 — both verified 2026-12-12 G1).

#### AC-INST-11 Console credentials are least-privilege (withdrawn)
Withdrawn (2026-12-11 r7: not requested — least-privilege review of the console credentials)

#### AC-INST-12 Inbound proxy configuration: internal and external proxy, one deployed in the MVP
*Trace:* FR-188, FR-141, FR-185, FR-088, UC-1 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the chart's values schema/documentation and the fixture install (one proxy configured
  for both sides, §4.1)
- **When** the schema is reviewed; the release's workloads are listed; and `a2a-caller` makes one
  sync agent call to `at-beta-stub-a` on `ep-bearer` through the internal base URL (from inside the
  platform network) and one through the external base URL (from outside the cluster)
- **Then** the schema offers separate `internal` and `external` proxy sections (the internal one
  for a different DNS zone), each usable on its own; the fixture release runs exactly **one**
  Inbound Auth Proxy workload; both calls are answered and appear in that proxy's logs with their
  side (`internal` / `external`) and in agentgateway's inbound access log before reaching the
  Runtime Agent (AC-ENDPOINT-31).

### 5.2 Authentication and roles (AC-AUTH)

#### AC-AUTH-01 Unauthenticated access is rejected
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client
- **When** it opens the UI and calls every documented API endpoint (list, get, create, display value)
- **Then** the UI redirects to the IdP; every API call returns 401 with no object data in the body.

#### AC-AUTH-02 Exempt endpoints
*Trace:* FR-001, FR-182 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client (no OIDC token)
- **When** it calls the console's health endpoints, sends a validly signed webhook delivery to an
  Endpoint URL on `ep-hook`, and makes an agent call to an Endpoint URL on `ep-open`
- **Then** health returns 200; the webhook delivery is accepted (202) and the `open` call is
  served by the Inbound Auth Proxy without any OIDC token (AC-ENDPOINT-10, AC-ENDPOINT-13); the
  console's own request log/trace shows no request for either.

#### AC-AUTH-03 Admin role from the group set in the Helm values
*Trace:* FR-001, FR-002, FR-141, UI-1, Q-7, UC-1 (step 4) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (A-23 accepted: OIDC login; the admin group is set in the Helm values).*
*(2026-12-14 G1, SP-40: no group claim was found for either MVP provider; `00` §23.)* *Revised
2026-12-14 (`00` §26.1 item 3; `09` A-70 answered):* a person is admin if their `sub` is listed in
ConfigMap `adc-admins` (Helm value `auth.adminSubjects`) **or**, when a groups claim is configured
(`auth.oidc.groupsClaim`), they are in `auth.adminGroup`. The group part below needs an IdP that
sends a groups claim (the test IdP, not Sign in with Cloudflare); the whitelist part runs with any
provider.
- **Given** the fixture values set `auth.oidc.groupsClaim` and the admin group to `adc-admins`;
  `alice` is in `adc-admins`, `carol` only in `adc-ops`
- **When** `alice` and `carol` log in via OIDC; the operator sets the admin group to `adc-ops` by
  `helm upgrade`; both log out and in again; the fixture value is restored
- **Then** before the upgrade the header shows `alice`'s identity with an `admin` badge and the
  API's current-identity endpoint reports role `admin`, while `carol` is `user`; after the upgrade
  `carol` is `admin` and `alice` is `user`; after the restore the original roles apply again.
- **And given** `dave` is in no group and the operator adds `dave`'s `sub` to
  `auth.adminSubjects` by `helm upgrade`
- **When** the change has reached the console's mounted `adc-admins` file and `dave` makes a
  request (no new login)
- **Then** `dave` is `admin` without a console restart; after his `sub` is removed again he is
  `user` on his next request once the change has reached the console.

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
- **Given** Worker `at-own` created by `bob` with all flags unset and no relationships (*r8,
  inputs §20.3:* otherwise it could not be deleted, FR-037)
- **When** `carol` edits its chain (inline text only) and then deletes it
- **Then** both actions succeed; the two commits name `sub-carol`; the creation commit names
  `sub-bob`.

#### AC-AUTH-08 Session and CSRF protection (withdrawn)
Withdrawn (2026-12-11 r7: not requested — session/CSRF design; authentication design is outside this effort, NFR-008)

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
chain, Model, Connection, GitRepository and Endpoint subscription lists), Model (contains its
credential reference), Connection and GitRepository (contain their credential bindings), Endpoint
(contains its credential reference); a credential may be a console Credential or a Kubernetes
Secret name + key (FR-048), the latter governed by the containing object's flags only (§5 note 5,
AC-CRED-23). Prompt and Credential contain nothing, so their adminRelate
has no effect (FR-018, Q-28). *Rewritten 2026-12-12 r8 (inputs §20.1, §20.2, §20.17; FR-017,
FR-018, FR-193–FR-195; superseded: the container rule above):* adminRelate is a flag on **each
relationship** the containing object holds; in the table below the column "adminRelate set"
names fixtures whose relationships are locked as defined in §4.2 (Worker: every relationship;
Model, Connection, GitRepository, Endpoint: the credential relationship only, which locks the
credential and how it is sent, not origins, rules or the remote URL). The last column is
withdrawn: no object carries adminRelate. Unless stated otherwise the install uses the **shipped** per-kind
defaults (§2.4; FR-011, FR-145), under which Endpoint behaves exactly like Model, Connection,
GitRepository and Credential (`00` §18.6: no special cases); changed defaults are AC-PERM-32.

| Kind | adminEdit set | adminEdit unset | adminConnect set | adminRelate set on the container's relationships (r8) | adminRelate set, no effect (contained only) — withdrawn r8 |
|---|---|---|---|---|---|
| Worker | `at-locked` | `at-alpha` | (no effect, AC-PERM-21) | `at-rel-src` | — |
| Prompt | `p-locked` | `p-base` | `p-restricted` | — | `p-safety` |
| Model | `stub-a` (default) | `stub-open` | `stub-locked`, `fable` | `at-model-rel` (AC-PERM-16) | `stub-pinned` (as contained in a Worker) |
| Connection | `echo-a-items` (default) | `echo-userconn` | `echo-b-ro` | `echo-userconn-rel` | `echo-relate` (as contained in a Worker) |
| GitRepository | `gh-test-ro` (default) | `gh-test-open` | `gh-test-restricted` | `gh-test-open-rel` | `gh-test-pinned` (as contained in a Worker) |
| Endpoint | `ep-bearer` (default) | `ep-user` | `ep-locked` | `ep-user-rel` | `ep-pinned` (as contained in a Worker) |
| Credential | `echo-a-token` (default) | `dev-managed` | `restricted-token` | — | `pinned-token` |

Every API assertion below is executed with direct API calls (bypassing the UI) to prove
server-side enforcement (FR-005); every UI assertion uses the browser.

#### AC-PERM-01 Shipped kind defaults on create
*Trace:* FR-011, FR-145, UI-3, UC-2, UC-3, UC-6, UC-19 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the fixture install with the chart's shipped per-kind defaults (§2.4) and `alice`
  opening "New" for each kind
- **When** the form is shown and she saves without touching the checkboxes
- **Then** the checkboxes next to Save are pre-set to: Model, Connection, GitRepository,
  Credential, Endpoint → Admin edit ticked, Admin connect unticked; Worker, Prompt → both
  unticked; there is no "Admin relate" checkbox next to Save, and every per-relationship "Admin
  relate" checkbox starts unticked (*r8, inputs §20.1*); the saved objects carry exactly these
  flags (API and manifest in git).

#### AC-PERM-02 Admin may override defaults at creation
*Trace:* FR-011, UC-3, UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` creates a Credential with Admin edit unticked, a Model with Admin connect
  ticked and Admin relate ticked on its credential, and a Worker with Admin relate ticked on its
  first chain entry only (*revised 2026-12-12 r8, inputs §20.1:* was "a Prompt with Admin relate
  ticked")
- **When** she saves
- **Then** each object carries exactly the chosen flags; the Model stores
  `credentialAdminRelate: true` and the Worker `adminRelate: true` on that chain entry only.

#### AC-PERM-03 Kinds whose configured default is adminEdit can only be created by admin
*Trace:* FR-012, FR-145, UC-12 (d), UI-2, §5 matrix (create rows) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the shipped per-kind defaults and `bob` logged in
- **When** he views the Models, Connections, GitRepositories, Credentials and Endpoints lists, and
  sends API create requests for each of these kinds — once with default flags and once with all
  flags explicitly unset
- **Then** no "New" control is offered; every API create returns 403 `adminOnlyKind`; no commit
  is made; the five kinds behave identically (the same reason, the same UI).

#### AC-PERM-04 Users create Workers and Prompts with flags unset
*Trace:* FR-011, FR-012, UC-6, UC-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he creates a Prompt and a Worker without specifying flags
- **Then** both are created with all flags unset, and the commits name `sub-bob`.

#### AC-PERM-05 Only admin changes flags
*Trace:* FR-010, FR-023, UC-12 (e), UI-3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` and one fixture object per kind whose other fields he may edit (`at-alpha`,
  `p-base`, `stub-open`, `echo-userconn`, `gh-test-open`, `ep-user`, `dev-managed`)
- **When** he sends an update that toggles any one flag (each flag, each kind), and a create of a
  Worker/Prompt with any flag set
- **Then** each request returns 403 `flagsAdminOnly`, nothing is committed, and the object's
  flags are unchanged. Toggling `internal`/`external` on `ep-user` is not a permission-flag change
  and succeeds (AC-ENDPOINT-05).

#### AC-PERM-06 Admin changes flags
*Trace:* FR-010, UC-11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and one object per kind
- **When** she toggles each flag on and off and saves
- **Then** each save produces one commit whose message names `sub-alice`;
  the new flag value governs the next user request immediately after the save (verified by a
  `bob` request in the same test, no re-login).

#### AC-PERM-07 Read is unconditional
*Trace:* FR-013, UC-12 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures, including objects with every flag set
- **When** `bob` lists and gets every kind
- **Then** every object is returned with its fields, flags and associations; the only
  withheld data are Credential values (AC-PERM-23).

#### AC-PERM-08 adminEdit governs update
*Trace:* FR-014, FR-022, UC-12 (a), UI-4, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the adminEdit-set and adminEdit-unset fixtures of each kind (table above)
- **When** `alice` updates a field of each; `bob` updates a field of each adminEdit-unset fixture;
  `bob` updates a field of each adminEdit-set fixture (API) and opens its form (UI)
- **Then** `alice`: success for all; `bob` unset: success with a commit naming `sub-bob`
  (including non-additive edits such as removing a rule or lowering `maxTokens` — "edit is
  edit"); `bob` set: 403 `adminEdit` naming the resource, no commit, and the form is read-only
  with "Only an admin can edit this resource" and Save/Delete hidden or disabled.

#### AC-PERM-09 adminEdit governs delete
*Trace:* FR-014, FR-037, §5 matrix (note 6) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-12 round 8 (inputs §20.3): the copies hold no relationship and nothing
references them, so only adminEdit decides; FR-021 withdrawn.*
- **Given** disposable copies of each kind, one with adminEdit set and one unset
- **When** `bob` deletes each; `alice` deletes the remaining adminEdit-set copies
- **Then** `bob`: unset → deleted (one commit); set → 403 `adminEdit`, no commit, Delete not
  offered in the UI; `alice`: deleted.

#### AC-PERM-10 adminConnect governs attaching to a Worker
*Trace:* FR-015, FR-111, FR-177, UC-7, UC-12 (b), UI-5, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-alpha` (flags unset) and adminConnect fixtures `p-restricted`,
  `stub-locked`, `fable`, `echo-b-ro`, `gh-test-restricted`, `ep-locked`
- **When** `bob` opens the Worker form and the pickers; then sends API updates adding each
  adminConnect fixture; then adds `p-style`, `stub-b`, `echo-relate`, `gh-test-open`, `ep-open`
  (adminConnect unset); then `alice` adds each adminConnect fixture
- **Then** in the UI each adminConnect item is listed but greyed out, unselectable, with the
  tooltip "Only an admin can attach this …"; each `bob` API add returns 403 `adminConnect` naming
  the resource; the unset items attach successfully; `alice`'s adds succeed.

#### AC-PERM-11 adminConnect governs binding a Credential
*Trace:* FR-015, Q-3, §5 matrix (Credential connect) · *Priority:* MVP-must · *Verify:* automated e2e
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
  succeeds, and the Runtime Agent `at-alpha-stub-b` keeps running and answering at its Endpoint
  URL; `bob` cannot attach `stub-b` to another Worker (403 `adminConnect`).

#### AC-PERM-13 adminConnect race between load and save
*Trace:* UC-7 (7a), FR-015 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has the Worker form open with `stub-open` selected but not yet saved
- **When** `alice` sets adminConnect on `stub-open` and then `bob` saves
- **Then** the save is rejected with 403 `adminConnect` naming `stub-open`; nothing is committed.

#### AC-PERM-14 adminRelate on the target protects existing associations
Withdrawn (2026-12-10: associations are "contains" relations; the contained object's adminRelate
does not govern them, inputs §13.5 / FR-017. Replaced by AC-PERM-30.)

#### AC-PERM-15 Admin relate on a Worker's relationships protects each of them
*Rewritten 2026-12-12 r8 (inputs §20.1, §20.2, §20.17; superseded: the whole Worker's lists were
locked by an object-level flag, adding and reordering were denied and inline text stayed
editable).*
*Trace:* FR-017, FR-018, FR-019, FR-020, FR-177, FR-194, FR-195, UC-12 (c), UC-21 (2a), UI-6, UI-36, inputs §20.1, §20.17, §5 matrix (Worker relate-edit, reorder, subscribe, unsubscribe) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-rel-src` (adminEdit unset; Admin relate set by `alice` on every relationship:
  chain `[p-base, inline INLINE-R]`, Model `stub-a`, Connection `echo-a-items`, GitRepository
  `gh-test-ro` and subscription `ep-bearer`)
- **When** `bob` tries (API and UI) to: (1) remove or replace any of those relationships (incl.
  `INLINE-R` and the `ep-bearer` subscription); (2) edit the text of `INLINE-R`; (3) clear Admin
  relate on one of them; (4) add `p-style`, `stub-b`, `echo-userconn`, `gh-test-open` and
  `ep-open` (none adminConnect) and a new inline text item; (5) move `INLINE-R` above `p-base`;
  (6) remove the entries he added in (4); (7) add an entry with Admin relate ticked (crafted API
  request)
- **Then** (1) and (2) return 403 `adminRelate` naming `at-rel-src` and the locked relationship;
  (3) and (7) return 403 `flagsAdminOnly`; nothing is committed for them; (4), (5) and (6) each
  succeed with one commit, the new entries stored without `adminRelate` and the moved entry still
  locked; in the UI each locked entry shows a lock and a greyed, ticked "Admin relate" checkbox,
  its remove / edit controls are disabled and `INLINE-R` is read-only, while its move controls,
  the "add" controls and the unlocked entries stay enabled; `alice` can perform every change.

#### AC-PERM-16 Admin relate on a credential relationship locks only the credential and how it is sent
*Rewritten 2026-12-12 r8 (inputs §20.1, §20.5, §20.12, §20.21; superseded: object-level
adminRelate on the container and per-rule bindings).*
*Trace:* FR-017, FR-018, FR-020, FR-184, FR-193, UC-16, UI-6, UI-37, inputs §20.1, §5 matrix (Model, Connection, GitRepository and Endpoint relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** adminEdit unset and Admin relate set on the **credential relationship** of: (a)
  Connection `echo-userconn-rel` (credential `dev-managed`); (b) Model `at-model-rel` created by
  `alice` (credential `stub-inference`); (c) GitRepository `gh-test-open-rel` (credential
  `dev-managed`, Basic `x-access-token`); (d) Endpoint `ep-user-rel` (credential
  `ep-dev-token-2`); (e) a disposable copy of `gh-test-open` (credential relationship unlocked)
- **When** `bob` removes or replaces the credential in (a)–(d) (incl. switching to a Kubernetes
  Secret name + key), changes how it is sent ((a) header name and format; (c) scheme and
  username); he also edits fields outside the credential ((a) adds an origin rule and changes an
  origin URL; (b) `maxTokens` and the API endpoint; (c) the remote URL; (d) description and the
  internal side flag); and he rebinds (e) to `dev-managed`
- **Then** every credential change on (a)–(d) returns 403 `adminRelate` naming the container and
  its credential relationship, with no commit; every edit outside the credential succeeds (the
  lock never covers origins, rules, the remote URL or the API endpoint); the rebinding of (e)
  succeeds; in the UI only the credential block of (a)–(d) shows the lock; `alice` can perform
  every change.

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
*Trace:* FR-037, FR-200, UC-13 (1b, 1c), UI-40, Q-28 (FR-021 withdrawn) · *Priority:* MVP-must · *Verify:* automated e2e
*Rewritten 2026-12-12 round 8 (inputs §20.3): no one may delete a Worker that holds a
relationship; a user who cannot remove a relationship (Admin relate) cannot delete the object.
r7 expectation, superseded: `bob` got 403 `adminRelate`, `alice`'s delete succeeded and `bob`'s
delete of `at-rel-tgt` succeeded.*
- **Given** a disposable copy of `at-rel-src` (adminEdit unset, relationships with Admin relate
  set), and Worker `at-rel-tgt` (flags unset) that contains `p-safety`, `stub-pinned`,
  `echo-relate`, `gh-test-pinned` and a subscription to `ep-pinned`
- **When** `bob` deletes the copy of `at-rel-src`; then `alice` deletes it; `bob` tries to remove
  its Admin relate relationships; `alice` removes them and deletes it; `bob` deletes `at-rel-tgt`,
  then removes its relationships and deletes it again
- **Then** `bob`'s and `alice`'s first deletes of the copy both return `409` `inUse` listing the
  held objects in `contains`, no commit, and Delete is disabled for both in the UI; `bob`'s
  removal is denied (403 `adminRelate`); after `alice` removes them her delete succeeds;
  `bob`'s first delete of `at-rel-tgt` returns `409` `inUse`, the second succeeds.

#### AC-PERM-21 adminConnect on a Worker has no effect
*Trace:* FR-015, Q-3, §5 matrix (Worker connect) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` sets adminConnect on `at-beta`
- **When** `bob` edits `at-beta` and views its Endpoint URLs
- **Then** both succeed; the checkbox shows the set state greyed out.

#### AC-PERM-22 Invocation is not an edit
Withdrawn (2026-12-10: the console does not invoke agents; FR-080 withdrawn, Q-4 resolved. Who may
call an agent is decided by the Inbound Auth Proxy according to the Endpoint type, FR-172; see
AC-ENDPOINT-11…13.)

#### AC-PERM-23 Credential value visibility follows adminEdit; display at any time
*Trace:* FR-016, FR-041, NFR-002, UC-12 (f), UC-16 (step 3), UI-12, §5 matrix (Credential display value) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (inputs §19.2: anyone permitted to set the value may display it at any time; audit clause removed, A-29).*
- **Given** `echo-a-token` (adminEdit set) and `dev-managed` (adminEdit unset)
- **When** `alice` and `bob` list and get both Credentials, and each requests the value of both;
  `bob` requests the value of `dev-managed` again later in the run, after `alice` has changed it
- **Then** no list/get response for anyone contains a value; `alice` can display both; `bob` can
  display `dev-managed`, each time with its current value; `bob`'s request for `echo-a-token`
  returns 403 `credentialValue` and the UI shows "•••• (admin only)" with no display control.

#### AC-PERM-24 User-managed Credential lifecycle
*Trace:* UC-16, FR-016, FR-044, FR-045, §5 matrix (Credential set value, delete; user flag unset) · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-044 (pick-up of a changed value, `09` group B)~~ — *answered 2026-12-12 G1 (SP-07)* · ~~*Pending owner decision (2026-12-12 G1 consistency):* `09` A-59, A-60~~ — *answered 2026-12-14 (`00` §26.2 item 4)*
*Revised 2026-12-11 r7 (no timing parameter; pick-up pending the spike).* *(2026-12-12 G1, SP-07:)*
the dependants pick up a changed value without restart; in the MVP's Vault store the value
first has to reach Vault: the `write-value` commit bumps a force-sync annotation on the
PushSecret and ArgoCD sync waves apply the PushSecret before the consumers' ExternalSecrets
(`09` A-59, A-60, answered 2026-12-14).
- **Given** `dev-managed` (adminEdit unset; `echo-userconn`'s credential relationship unlocked,
  r8) bound to `echo-userconn`, attached to
  Worker `at-user`
- **When** `bob` displays it, changes its value, edits its description, unbinds it from
  `echo-userconn`, and deletes a disposable copy of it
- **Then** all succeed; the new value is held in the secret/ESO store and the value change produces
  no git diff containing the value; once the dependants have picked up the new value (FR-044,
  spike) `at-user`'s probe is recorded at `echo-origin` with the new value; deleting the copy deletes
  its value (AC-DEL-05).

#### AC-PERM-25 Admin later sets adminEdit on a user-managed Credential
*Trace:* UC-16 (3a), FR-016 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` can display `dev-managed`
- **When** `alice` sets adminEdit on it
- **Then** `bob`'s next display and update return 403 (`credentialValue` / `adminEdit`) without
  re-login.

#### AC-PERM-26 Permission checkboxes next to Save
*Trace:* UI-3, UI-21, FR-010, FR-145, inputs §3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the create and edit forms of all seven kinds
- **When** `bob` opens each (create where allowed; edit for fixtures with various flag states)
  and `alice` opens each
- **Then** the checkboxes "Admin edit", "Admin connect" are rendered in the same control group as
  the Save button (*revised 2026-12-12 r8, inputs §20.1:* "Admin relate" is no longer there; it
  is shown per relationship, AC-PERM-15, AC-PERM-16); for `bob` they are always disabled (`disabled` and
  `aria-disabled`) and their checked state equals the object's flags (or the configured kind
  defaults on create);
  for `alice` they are enabled; on the Endpoint form the `Internal`/`External` checkboxes are
  visually separate from them (UI-21).

#### AC-PERM-27 Denials are structured
*Trace:* FR-005, FR-023, UC-12 (postcondition), UI-14 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (denial metric and audit entries removed, FR-153, A-29).*
- **Given** the denied requests of AC-PERM-03…AC-PERM-31 and AC-ENDPOINT-05, -20, -21, -22
- **When** their responses and the UI messages are examined
- **Then** each response is 403 with one of the reasons `adminEdit`, `adminConnect`,
  `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`, `secretRefAdminOnly`
  (*added 2026-12-16, inputs §33; AC-CRED-25*) (FR-023) and identifies the
  resource/association; the UI renders a human-readable message naming the flag and resource;
  nothing is changed.

#### AC-PERM-28 Admin is informed about existing users of a newly restricted resource (withdrawn)
Withdrawn (2026-12-11 r7: not requested — informing the admin about existing users of a newly restricted resource)

#### AC-PERM-29 Permission matrix completeness
*Trace:* §5 matrix · *Priority:* MVP-must · *Verify:* inspection
- **Given** the automated test report
- **When** it is compared with §6 (row coverage table) of this document
- **Then** every one of the 55 active matrix rows (57 rows of spec §5 minus the withdrawn rows
  "Worker invoke Runtime Agent" and the Worker harness row, rows 8 and 10 of §6) has at least one
  passing automated test for each of its applicable columns (admin, user flag unset, user flag
  set); the three "no effect" rows (Worker connect, Prompt relate-edit, Credential relate-edit) are verified
  as having no effect.

#### AC-PERM-30 A lock governs only its own relationship
*Rewritten 2026-12-12 r8 (inputs §20.1, §20.17; superseded: "adminRelate on a contained object
does not govern the association" — objects no longer carry adminRelate).*
*Trace:* FR-017, FR-018, FR-195, UI-6, UI-36, inputs §20.1, §20.17, §5 matrix (Prompt relate-edit, Credential relate-edit), UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-rel-tgt` (flags unset) created by `alice` with chain `[p-safety, p-base,
  p-safety]` where only the **first** `p-safety` entry has Admin relate, Models `stub-pinned`
  (locked) and `stub-a` (unlocked), Connection `echo-relate` (unlocked) and a subscription to
  `ep-pinned` (unlocked); Connection `echo-userconn` (both flags unset)
- **When** `bob` removes the second `p-safety` entry, `p-base`, `stub-a`, `echo-relate` and the
  `ep-pinned` subscription; moves the locked `p-safety` entry to the end; adds `p-style`; binds
  `pinned-token` as `echo-userconn`'s credential and unbinds it; then tries to remove the locked
  `p-safety` entry and `stub-pinned`; and opens the Prompt `p-safety` and Credential
  `pinned-token` forms
- **Then** every change except the last two removals succeeds with one commit naming `sub-bob`;
  the two removals return 403 `adminRelate` naming the locked relationship; locks appear only on
  the locked entries; the Prompt and Credential forms have no "Admin relate" checkbox.

#### AC-PERM-31 The contained object's adminConnect governs adding only
*Trace:* FR-015, FR-017, FR-019, inputs §13.5, §5 note 3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-conn` (flags unset) to which `alice` attached `stub-locked` and `p-restricted`
  (adminConnect set), and `echo-userconn` (flags unset) whose rule `alice` bound to
  `restricted-token` (adminConnect set)
- **When** `bob` removes `stub-locked` and `p-restricted` from `at-conn` and unbinds
  `restricted-token`; then tries to add each back
- **Then** the removals succeed (flags of the contained object never block removing it); each
  re-add returns 403 `adminConnect` naming the contained object, with no commit.

#### AC-PERM-32 Changing the per-kind defaults in the Helm values changes who may create a kind
*Trace:* FR-011, FR-012, FR-145, FR-174, UI-3, UI-21, UC-12 (d), UC-19, §5 matrix (create rows, note 1) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** install variant K (§4.1): the installer changed only the Endpoint and Credential
  defaults to adminEdit unset and the Endpoint create flags to `internal` and `external`; all
  other kinds keep the shipped defaults
- **When** `bob` opens the Endpoints and Credentials lists and creates Endpoint `at-ep-userk`
  (type `bearer-token`) selecting Credential `at-tok-userk` that he first creates as a Credential
  with an entered value; `bob` sends API creates for a Model, a Connection and a GitRepository;
  `alice` opens Endpoints → New; then the operator restores the shipped defaults by `helm upgrade`
  and `bob` repeats the Endpoint create
- **Then** under variant K "New" is offered to `bob` for Endpoints and Credentials, both creates
  succeed with one commit each naming `sub-bob`, the objects carry adminEdit, adminConnect and
  adminRelate unset, and `bob`'s permission checkboxes are greyed out showing these defaults; the
  Endpoint form pre-ticks `Internal` and `External`; the Model, Connection and GitRepository
  creates return 403 `adminOnlyKind`; `alice`'s form shows Admin edit unticked for Endpoint; the
  Endpoint path is the same as for any other user-creatable kind (no Endpoint-specific rule or
  message); after restoring the shipped defaults `bob`'s Endpoint create returns 403
  `adminOnlyKind` while the objects created before keep their flags and stay editable by `bob`.
  The same run with install variant K2 shows the rule for every other kind: `bob` creates a Model,
  a Connection and a GitRepository (selecting existing Credentials) successfully, and his Worker
  and Prompt creates return 403 `adminOnlyKind` while `alice`'s succeed with Admin edit pre-ticked.

### 5.4 Credential lifecycle (AC-CRED)

#### AC-CRED-01 Admin creates a Credential with a value typed into the value field
*Trace:* UC-2, FR-040, FR-041, FR-043, FR-046, FR-048, FR-130, FR-240 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (value text field, FR-043; the console creates the manifests that make the value available in the cluster, FR-048).*
- **Given** `alice`
- **When** she creates Credential `at-cred` (type `bearer-token`) typing a canary value into the
  value field
- **Then** one commit adds a Credential ConfigMap (envelope of §2.4) that contains only metadata
  and a reference to the secret/ESO entry (no value, no `kind: Secret` with `data`/`stringData`);
  the value is written through ESO (an ESO `PushSecret` for the entry is observable in the cluster,
  inputs §13.8; *r7 third set, `00` §19.6 D-Q-48:* the value is held in a Kubernetes Secret in the
  console namespace and the `PushSecret` manifest is in the GitOps repo) and is retrievable from the secret/ESO store by the harness; the console has
  created the manifests (ESO `ExternalSecret`) that make the value available as a Kubernetes Secret
  in the cluster; list/get responses contain no value. *(Revised 2026-12-12 r9, `00` §21.2,
  FR-240:)* the commit holds exactly one `PushSecret` for `at-cred`, with `deletionPolicy: Delete`
  and one data entry; in the MVP environment (Vault, §3.1) the harness reads the canary from
  `at-cred`'s own Vault path under the single property `value`, and no other Credential's value
  is at that path; the console made no request to Vault (Vault audit log: only ESO's role).

#### AC-CRED-02 Credential referencing an existing secret/ESO entry (withdrawn)
Withdrawn (2026-12-11 r7 third set: Design default (r7, not a product-owner decision), Q-57 — a Credential is always console-created and owned; attaching a pre-existing secret/ESO entry is withdrawn, FR-040, FR-046)

#### AC-CRED-03 Validation errors
*Trace:* UC-2 (2a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates a Credential with an invalid name (`Bad_Name`) and with an existing name
- **Then** an inline validation error is shown; nothing is written to secret/ESO; no commit.

#### AC-CRED-04 secret/ESO write failure leaves no partial state
*Trace:* UC-2 (4a), FR-043 · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** the console's write access to the secret/ESO store is revoked by the harness
  *(revised 2026-12-12 r9, `00` §21.2: that is its write access to Secrets in the console
  namespace — the console has no access to the provider itself, FR-240)*
- **When** `alice` creates a Credential with an entered value, and separately a Credential whose
  value was filled with **Generate**
- **Then** both saves fail with an error that names the store problem and contains no value; no
  commit is made; no Credential appears in the console.

#### AC-CRED-05 Unresolvable reference surfaces an error status (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-CRED-06 (withdrawn)
Withdrawn (2026-12-10 r6: no inline Credential creation — the Endpoint form no longer generates a
shared secret or token, `00` §18.7, FR-047; generation on the Credential form is AC-CRED-21, the
selection-only Endpoint form AC-CRED-22, AC-ENDPOINT-02/03.)

#### AC-CRED-07 Change a Connection credential's value without editing dependants
*(2026-12-16, inputs §31: "Connection credential" = the credential of a Connection origin.)*
*Trace:* UC-14, FR-044 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-044 (pick-up of a changed value, `09` group B)~~ — *answered 2026-12-12 G1 (SP-07)* · ~~*Pending owner decision (2026-12-12 G1 consistency):* `09` A-59, A-60~~ — *answered 2026-12-14 (`00` §26.2 item 4)*
*Revised 2026-12-11 r7 (no timing parameter, no audit entry; pick-up pending the spike).*
*(2026-12-12 G1, SP-07:)* agentgateway picks up the changed Connection credential without
restart; in the MVP's Vault store the value first reaches Vault through the force-sync bump on
the PushSecret, ordered before the consumers' re-read by ArgoCD sync waves (`09` A-59, A-60).
- **Given** `at-beta` successfully probes `GET /items/1` and `echo-origin` records
  `echo-a-token`'s current value
- **When** `alice` changes `echo-a-token` to a new canary
- **Then** the secret/ESO entry holds the new value; `echo-a-items` and `at-beta` were not edited;
  any git change caused by the change contains no value; once the dependants have picked up the
  new value (FR-044, spike) probes are recorded with the new value and not with the old one.

#### AC-CRED-08 Change the inference credential's value
*Trace:* UC-14 (step 3), FR-044, FR-053 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-044 (`09` group B)~~ — *answered 2026-12-12 G1 (SP-07)* · ~~*Pending owner decision (2026-12-12 G1 consistency):* `09` A-59, A-60, A-61~~ — *answered 2026-12-14 (`00` §26.2 item 4)*
*Revised 2026-12-11 r7 (no timing parameter; pick-up pending the spike).*
*(2026-12-12 G1, SP-07:)* the kagent runtime picks up the new key without restart — at once for
new conversations, while a conversation that was already running keeps the old key for up to
about 5 minutes (`09` A-61: accepted 2026-12-14); in the MVP's Vault store the value first
reaches Vault through the force-sync bump on the PushSecret, ordered by ArgoCD sync waves
(`09` A-59, A-60).
- **Given** `stub-llm` accepts the current `stub-inference` value
- **When** `alice` changes `stub-inference` and the harness switches `stub-llm` to accept only the
  new value
- **Then** once the runtime has picked up the new value (FR-044, spike) agent calls to
  `at-beta-stub-a` succeed again and `stub-llm` records the new key (sent by the kagent runtime per
  the Model's runtime configuration, `06` §3.2).

#### AC-CRED-09 Generate a new Endpoint shared secret or token
*Trace:* UC-14 (steps 1, 2, 4), FR-043, FR-044, FR-181, UI-12 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (Generate on the value field, FR-043; overlap window removed, A-15; display at any time, FR-016).*
- **Given** `hook-sender` succeeds against `at-hook-stub-a` on `ep-hook`, and `a2a-caller`
  succeeds against `at-beta-stub-a` on `ep-bearer`, each with the current value
- **When** `alice` opens the Credentials `ep-hook-secret` and `ep-bearer-token`, clicks **Generate**
  on each and saves; displays each value; and updates `hook-sender` and `a2a-caller` with the new
  values
- **Then** each value field is filled with a new random value that differs from the old one; the
  displayed value equals the stored one; once the Kubernetes Secret holds the new value the
  Inbound Auth Proxy accepts requests with the new values (`202` / `200`) and rejects requests
  with the old values (`401`), without a proxy restart (FR-181).

#### AC-CRED-10 Overlap window for Endpoint secrets and tokens (withdrawn)
Withdrawn (2026-12-11 r7: not requested — rotation overlap window, A-15)

#### AC-CRED-11 Externally managed values
Withdrawn (2026-12-10: the console now also reads and writes values of pre-existing provider
entries, inputs §13.8 / FR-046; "Rotate offers only Force refresh" no longer holds. Replaced by
AC-CRED-16…AC-CRED-19.)

#### AC-CRED-12 Display mechanics
*Trace:* FR-016, FR-041, NFR-001, UI-12, Q-5 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (display at any time, no time limit, inputs §19.2).*
- **Given** `alice` displays `echo-a-token` in the UI
- **When** the page is reloaded and browser storage is inspected
- **Then** the value is masked after reload until it is displayed again; it is not present in
  `localStorage`, `sessionStorage`, IndexedDB, cookies or the URL, and was delivered only by the
  explicit display request (not by list/get).

#### AC-CRED-13 No secret value ever in the GitOps repo
*Trace:* FR-041, NFR-001, inputs §6 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the complete automated suite has run (including value changes, Generate and
  deletions)
- **When** the harness clones the GitOps repo and runs a canary scan over every blob reachable
  from any ref and every commit message (`git log --all -p`, plus `git rev-list --all --objects`
  for deleted files), and lists all manifest kinds
- **Then** the scan is clean and no manifest is a `Secret` carrying `data` or `stringData`.

#### AC-CRED-14 Outgoing commits are scanned for known secrets (withdrawn)
Withdrawn (2026-12-11 r7: not requested — commit secret scanning, FR-132)

#### AC-CRED-15 Credential status (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-CRED-16 Displaying a pre-existing entry follows the permission rules (withdrawn)
Withdrawn (2026-12-11 r7 third set: Design default (r7, not a product-owner decision), Q-57 — a Credential is always console-created and owned; attaching a pre-existing secret/ESO entry is withdrawn, FR-040, FR-046)

#### AC-CRED-17 Write a pre-existing entry through ESO PushSecret (withdrawn)
Withdrawn (2026-12-11 r7 third set: Design default (r7, not a product-owner decision), Q-57 — a Credential is always console-created and owned; attaching a pre-existing secret/ESO entry is withdrawn, FR-040, FR-046)

#### AC-CRED-18 Force refresh for values rotated in the provider (withdrawn)
Withdrawn (2026-12-11 r7: not requested — "Force refresh" action)

#### AC-CRED-19 Deleting a Credential never deletes a pre-existing entry (withdrawn)
Withdrawn (2026-12-11 r7: not requested — protection of pre-existing entries on deletion; FR-045 says deleting a Credential deletes its value (§9 I-37))

#### AC-CRED-20 Overwriting an existing provider entry needs explicit confirmation (withdrawn)
Withdrawn (2026-12-11 r7: not requested — overwrite guard, UI-20, A-36)

#### AC-CRED-21 The value field is a text field with a Generate button
*Trace:* FR-043, FR-040, UC-2 (step 2), UC-14 (step 1), UI-12 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (inputs §19.2, A-44: text field + Generate on every Credential; type restriction, entropy figure and one-time display removed).*
- **Given** `alice` opens Credentials → New
- **When** she types a value into the value field and then clears it; clicks **Generate** twice;
  edits the generated text by hand; then creates `at-gen-hook` (type `webhook-shared-secret`) and
  `at-gen-tok` (type `bearer-token`) each with a value filled by **Generate**
- **Then** the value field accepts typed text; each **Generate** fills it with a new random
  secret in Standard Webhooks format (`whsec_` followed by base64 of random bytes, `00` §19.6
  Q-50; generated in the browser, no request is sent, D-Q-43) that differs from the previous one
  and can still be edited; each save makes one commit with the reference
  only; the stored values equal the field contents at save time and can be displayed later
  (FR-016); the two values differ; no value appears in git (canary scan after registering them).

#### AC-CRED-22 Credential fields offer a Credential or a Kubernetes Secret name + key; no inline creation
*Trace:* FR-047, FR-048, FR-173, UC-3, UC-4, UC-5, UC-19, UI-5, UI-12, UI-19, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-11 r7 (inputs §19.2: every credential field offers the two choices of FR-048; Credential-type filtering removed).*
- **Given** `alice` opens the create and edit forms of Model, Connection (rule credential
  binding), GitRepository and Endpoint (types `webhook`, `bearer-token`), and the console's OpenAPI
  document
- **When** she inspects each credential field and sends API creates of an Endpoint and of a Model
  carrying an inline Credential (a nested Credential object, a `value` member or a `generate: true`
  member instead of a credential reference)
- **Then** each credential field lets her choose exactly one of: a console Credential (picker of
  existing Credentials) or a Kubernetes Secret name + key (two text fields); there is no
  "Create", "New" or "Generate" control; the schemas accept only a Credential reference by name or
  a Kubernetes Secret name + key; each inline request is rejected with 400 and no commit, and no
  Credential and no secret/ESO entry is created.

#### AC-CRED-23 Kubernetes Secret name + key: used, but its lifecycle is not managed by the console
*Trace:* FR-048, FR-090, FR-094, FR-050, FR-170, FR-172, UC-3, UC-4, UC-14 (postcondition), UC-19, UI-5, §5 note 5 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-11 r7 (inputs §19.2).*
- **Given** Kubernetes Secret `ext-creds` created by the harness (not through the console) in the
  runtime namespace and, identically, in the console namespace (each consumer reads it from its
  own namespace, `00` §19.5), with keys `echo` (a canary),
  `inference` (a canary accepted by `stub-llm`) and `token` (a canary)
- **When** `alice` creates Connection `at-echo-k8s` (origin `https://echo-a.test`, `GET /k8s/**`
  bound to `ext-creds`/`echo` as `Authorization: Bearer`), Model `stub-k8s` (credential
  `ext-creds`/`inference`) and Endpoint `at-ep-k8s` (type `bearer-token`, credential
  `ext-creds`/`token`, `internal`); `bob` creates Worker `at-k8s` with Model `stub-k8s`,
  Connection `at-echo-k8s` and a subscription to `at-ep-k8s`; the harness makes an agent call to
  `at-k8s-stub-k8s` on `at-ep-k8s` with `Authorization: Bearer <token>` that probes
  `GET /k8s/1`; then `alice` removes `at-k8s`'s Model, Connection and subscription (*r8, inputs
  §20.3:* a Worker with relationships cannot be deleted, FR-037) and deletes `at-k8s`,
  `at-ep-k8s`, `at-echo-k8s` and `stub-k8s`
- **Then** the objects store only the Secret name and key (git and API); the call is accepted,
  `stub-llm` receives the `inference` value as API key and `echo-origin` records the `echo` value;
  the console offers no value display, value field or Generate control for these references;
  the console creates no `PushSecret`, `ExternalSecret` or `Secret` for `ext-creds` and never
  modifies it (unchanged `resourceVersion`); after the deletions `ext-creds` still exists with all
  keys unchanged.

#### AC-CRED-24 Naming the Secret of a console Credential is neither checked nor prevented
*Trace:* FR-048 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-11 r7 (inputs §19.2).*
- **Given** console Credential `at-cred` (AC-CRED-01) and the name and key of the Kubernetes Secret
  that the console created for it (cluster inspection)
- **When** `alice` creates Connection `at-echo-same` whose credential names that Secret name + key
  (*revised 2026-12-12 round 8, inputs §20.5:* the Connection's one credential, was a rule binding;
  *revised 2026-12-16, inputs §31:* the credential of the Connection's one origin)
- **Then** the save succeeds with one commit and no warning or error about the Secret belonging
  to a console Credential.

#### AC-CRED-25 Only an admin sets, changes or removes a Kubernetes Secret name + key
*Trace:* FR-048, FR-023, inputs §33, §5 note 5 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-16 (inputs §33, bead adc-0ob.6; bead adc-eye.5.1).*
- **Given** `bob` (user); `alice` has created, with adminEdit unset and no Admin relate, copies
  `at-sr-model`, `at-sr-conn`, `at-sr-git` and `at-sr-ep` of `stub-open`, `echo-userconn`,
  `gh-test-open` and `ep-user` (each with its console Credential); Kubernetes Secret `ext-creds`
  (§4.2); `stub-a` (adminEdit set)
- **When** `bob`, through the API and the forms: (a) creates Connection `at-sr-new` whose origin
  credential is `ext-creds`/`echo`; (b) replaces the credential of each of the four copies with
  a Kubernetes Secret name + key of `ext-creds`; (c) replaces the credential of `stub-a` the same
  way; then `alice` does (b) for `at-sr-conn` (origin credential `ext-creds`/`echo`); then `bob`
  (d) changes that `secretRef`'s key, (e) replaces it with Credential `dev-managed`, (f) removes
  the origin carrying it, (g) keeps it unchanged and edits the description, renames the origin
  and changes its URL and rules, (h) on `at-sr-git` replaces its Credential with `dev-managed`;
  and `bob` opens the forms of `at-sr-conn` and `at-sr-git`
- **Then** (a), (b), (d), (e) and (f) are each refused with `403 secretRefAdminOnly` naming the
  object and the credential slot (for `at-sr-conn` the origin), whatever the object's flags, and
  make no commit; (c) is refused with 403 and no commit; `alice`'s change succeeds with one
  commit; (g) and (h) succeed with one commit each and (g) keeps the `secretRef` unchanged; in
  `bob`'s forms the "Kubernetes Secret" option of each credential slot is disabled with the
  reason and the stored `secretRef` of `at-sr-conn` is shown read-only, while a console
  Credential can still be selected. Deleting an object that carries a `secretRef` is governed
  by its adminEdit alone (AC-PERM-09).

### 5.5 Model CRUD (AC-MODEL)

#### AC-MODEL-01 Admin creates a Model
*Trace:* UC-3, FR-050, FR-051, FR-056, FR-047, FR-048, UI-19 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (API endpoint and credential required, A-30; provider-specific fields from the Helm chart, inputs §19.4).*
- **Given** `alice`, the fixture model list and field definitions (§4.1) and the existing
  Credential `anthropic-inference`
- **When** she creates Model `fable`: selects provider Anthropic and model `claude-fable-5-2`,
  enters API endpoint `https://api.anthropic.com`, selects Credential `anthropic-inference`, sets
  `maxTokens` 8192, leaves every other field empty, and ticks Admin connect
- **Then** one commit adds it with the provider, model id, API endpoint, credential reference and
  `maxTokens` only; it appears in every user's Model picker, greyed out for
  users (AC-PERM-10).

#### AC-MODEL-02 Model field validation
*Trace:* FR-050, FR-056, FR-030, FR-035, FR-048, UC-3 (2a, 2b, 4a), Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (API endpoint and credential required, A-30; name length and effort cases removed; fields per provider from the Helm values).*
*Revised 2026-12-12 r8 (inputs §20.4: an `http://` API endpoint is rejected).*
*Revised 2026-12-12 r9 (inputs §21.7, §21.8: Anthropic only for the MVP; the OpenAI cases are a Post-MVP clause).*
- **Given** `alice` and the fixture model list and field definitions (§4.1)
- **When** she submits (API, bypassing the UI) Models with: an invalid name (`Bad_Name`); the name
  of an existing Model; no API endpoint; an invalid API endpoint URL; an `http://` API endpoint
  (`http://api.anthropic.com`); no credential; a non-existent
  Credential; a model id not in the list (`anthropic` `claude-unknown`); a provider that is not
  configured (`openai` `stub-o1`, `bedrock` `stub-b1`); a field the Helm values do not define for the
  provider (`reasoningEffort` on an Anthropic Model); a value outside the field's allowed values
  (`cacheTTL: 2h`); a value of the wrong type (`maxTokens: 1.5`)
- **Then** each is rejected with a field-specific error; nothing is committed; model `anthropic`
  `stub-1` with `cacheTTL: 1h`, an API endpoint and a credential is accepted.
- **Post-MVP clause** (inputs §21.8; with the post-MVP OpenAI fixture): a model id not in the list
  (`openai` `gpt-unknown`), a listed model id under the wrong provider (`openai`
  `claude-haiku-5-5`) and `reasoningEffort: extreme` are rejected; model `openai` `stub-o1` with
  `reasoningEffort: low`, an API endpoint and a credential is accepted.

#### AC-MODEL-03 Runtime Agent name collisions are caught for new Models
*Trace:* FR-072, Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Model `c` and Worker `at-a-b` using `c` (Runtime Agent `at-a-b-c`), and Worker `at-a`
  without Models
- **When** `alice` creates Model `b-c` and then `bob` adds it to `at-a`
- **Then** creating `b-c` succeeds (a new Model has no associations, so no Runtime Agent name
  exists yet — FR-072), and the Worker save is rejected naming the duplicate Runtime Agent
  name `at-a-b-c`; no commit for the rejected save.

#### AC-MODEL-04 Editing a Model redeploys its Runtime Agents
*Trace:* FR-052, FR-054, FR-022 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (token limit is the provider-specific field `maxTokens`; no timing parameter).*
- **Given** `stub-a` (`maxTokens` 1024) used by `at-alpha` and `at-beta`
- **When** `alice` changes its `maxTokens` to 900
- **Then** one commit is made; after sync `stub-llm` records `max_tokens: 900` from both
  `at-alpha-stub-a` and `at-beta-stub-a`; the Runtime Agent ids and Endpoint URLs are unchanged.

#### AC-MODEL-05 Reasoning level is applied or reported as not applied
Withdrawn (2026-12-10: reasoning must be applied as adaptive thinking + `output_config.effort`,
inputs §13.3 / FR-054; "stored but not applied" is no longer acceptable. Replaced by AC-MODEL-10
and AC-MODEL-11, themselves withdrawn r3; effort is `default` only, covered by AC-MODEL-13/14.)

#### AC-MODEL-06 The inference Credential is never exposed to the Runtime Agent
*Trace:* FR-053, FR-094, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `at-beta-stub-a` is Ready and `stub-llm` authenticates requests with the
  `stub-inference` canary (injected by the kagent runtime from the ModelConfig, `06` §3.2)
- **When** the harness (a) inspects the Runtime Agent pod spec, environment, mounted volumes and
  in-pod files (`kubectl exec … env; grep -r` over mounted paths) for the canary, and (b) scans
  all requests recorded by `stub-llm` (messages and tool results)
- **Then** the canary is found only in the `x-api-key`/authorization header received by
  `stub-llm` and nowhere else.

#### AC-MODEL-07 The Model's API endpoint is reachable for the agents of Workers that use it
*Trace:* FR-053, FR-091 · *Priority:* MVP-must · *Verify:* automated e2e · *Spike done (2026-12-12 G1, SP-03; was "Pending spike: FR-053"):* the Model's API endpoint is reachable with and without Connections (`06` §3.6); an HTTPS `stub-llm` behind the test CA is `06` V-42
*Revised 2026-12-11 r7 (A-30).*
- **Given** Worker `at-nocon` with Model `stub-a` and no Connections
- **When** it is invoked with `#script:answer ok`
- **Then** the invocation succeeds (`stub-llm` records the inference request).

#### AC-MODEL-08 Real Anthropic Models work
*Trace:* FR-050, FR-051, FR-054, inputs §10 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (API endpoint and credential per A-30).*
- **Given** `at-real` with `haiku` and `sonnet`, and a Worker created by `alice` with `fable`,
  each subscribed to `ep-bearer`
- **When** each Runtime Agent is called with "Reply with the word PONG"
- **Then** each returns a non-empty answer containing `PONG`; the trace shows the configured model
  id.

#### AC-MODEL-09 Unreachable endpoint is saved with a warning (withdrawn)
Withdrawn (2026-12-11 r7: not requested — connectivity warning for an unreachable Model endpoint)

#### AC-MODEL-10 (withdrawn)
Withdrawn (2026-12-10 r3: effort values other than `default` are not offered until the kagent
harness supports them upstream, inputs §15.4; FR-054. Replaced by AC-MODEL-14.)

#### AC-MODEL-11 (withdrawn)
Withdrawn (2026-12-10 r3: there is no Helm reasoning switch and no corresponding Model status
condition, inputs §15.4; FR-055 withdrawn.)

#### AC-MODEL-12 (withdrawn)
Withdrawn (2026-12-10 r3: no thinking is requested, so there is no thinking-with-tool-use loop to
accept; tool use on the harness is covered by AC-GITREPO-13 and AC-EGRESS-01.)

#### AC-MODEL-13 Model form: provider, model, API endpoint, credential and the Helm-defined fields
*Trace:* UI-19, FR-050, FR-056, UC-3 (step 2) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (effort dropdown replaced by the provider-specific fields defined in the Helm values, inputs §19.4).*
*Revised 2026-12-12 r9 (inputs §21.7, §21.8): MVP — the provider selector offers exactly Anthropic; the MVP checks the
Anthropic model list and fields and the edit form of `stub-a` (`maxTokens` 1024, all other fields
empty). The text below, with three providers and `oai-high`, is a **Post-MVP clause**.*
- **Given** the fixture model list and field definitions (§4.1); `alice` opens Models → New and the
  edit form of `oai-high`
- **When** she selects each provider (Anthropic, Bedrock, OpenAI) in turn and opens the model
  selector each time
- **Then** the provider selector offers exactly Anthropic, Bedrock and OpenAI; the model selector
  lists exactly the models the Helm values list for the selected provider, with no free-text
  entry; the API endpoint and credential fields are present and marked required; the form shows
  exactly the provider-specific fields the Helm values define for the selected provider (fixture:
  the chart defaults of AC-MODEL-20), with their allowed values where the values define them
  (e.g., `reasoningEffort`: `none`, `minimal`, `low`, `medium`, `high`, `xhigh`), all empty on
  create; the edit form of `oai-high` shows `reasoningEffort` `high` and all other fields empty.

#### AC-MODEL-14 Empty provider-specific fields are not stored and not sent
*Trace:* FR-050, FR-054, UC-3 (step 2), UI-19, inputs §19.4 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-11 r7 (replaces "effort `default` sends no effort field", inputs §19.4).*
*Revised 2026-12-12 r9 (inputs §21.8): the `at-oai-*` Runtime Agents and the OpenAI-mode check are a Post-MVP clause; the MVP runs the AC with `at-alpha-stub-a` only.*
- **Given** Ready Runtime Agents `at-alpha-stub-a` (Anthropic provider, only `maxTokens` set),
  `at-oai-oai-default` and `at-oai-oai-plain` (OpenAI provider, no provider-specific field set;
  `stub-llm` in OpenAI mode)
- **When** the harness reads the Models' manifests in the GitOps repo and the runtime model
  configuration generated for them, and each Runtime Agent is called with `#script:answer ok` and
  with `#script:stream 5 100` (`SendStreamingMessage`)
- **Then** the manifests contain no key for any empty field (no `null`, empty string or default
  value); the runtime model configuration sets no provider-specific field other than those set on
  the Model; no raw request body recorded by `stub-llm` contains a member that an empty field would
  set — Anthropic mode: `temperature`, `top_p`, `top_k`; OpenAI mode: `temperature`, `top_p`,
  `frequency_penalty`, `presence_penalty`, `seed`, `n`, `reasoning_effort` / `reasoning.effort`
  (defaults the runtime itself sends for an unset field, e.g. `max_tokens`, are not asserted, §8);
  all calls succeed.

#### AC-MODEL-15 Model names are free-form and never generated
*Trace:* FR-050, FR-051, FR-030, UC-3, Q-19, inputs §16.1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (no name length policy, no effort).*
- **Given** `alice` opens Models → New
- **When** she creates Models named `alpha2`, `x1` and `opus`, each with model `anthropic`
  `claude-haiku-5-5`, an API endpoint and a credential
- **Then** every name is accepted exactly as entered (only the rules of FR-030 apply; no name has
  to describe provider, model id or fields); the form has no "generate name" control and does not
  pre-fill or alter the name from the model id or fields; the API stores the names unchanged.

#### AC-MODEL-16 Set provider-specific fields reach the inference request
*Trace:* FR-054, FR-050, FR-056, FR-052, UC-3, inputs §19.4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (any Helm-defined field, incl. OpenAI `reasoningEffort`, inputs §19.4).*
*Revised 2026-12-12 r9 (inputs §21.8): the MVP runs the `stub-a` part only (`temperature: 0.3`, `topK: 5`, then cleared); every `oai-high` step and assertion is a Post-MVP clause.*
*(2026-12-14, owner B2, inputs §26.2 item 2: `temperature`, `topP`, `topK` and `tls.disableVerify` are not shipped; the MVP example field is now `promptCaching` / `maxTokens`. MVP `stub-a` part: `maxTokens: 512`, then cleared; the requests carry `max_tokens: 512`, after clearing the runtime default `max_tokens: 8192` (`09` A-71).)*
- **Given** Ready Runtime Agents `at-oai-oai-high` (Model `oai-high`: OpenAI, `stub-o1`,
  `reasoningEffort: high`; `stub-llm` in OpenAI mode) and `at-beta-stub-a` (Model `stub-a`)
- **When** each is called with `#script:answer ok`; then `alice` sets on `oai-high`
  `reasoningEffort: low`, `temperature: 0.2` and `seed: 7`, and on `stub-a` `maxTokens: 512`,
  and the calls are repeated after sync; then she clears every field she set and the
  calls are repeated again
- **Then** the first `oai-high` requests carry `reasoning_effort: "high"` (Chat Completions;
  `reasoning.effort` with the Responses API); after the first edit the requests carry
  `reasoning_effort: "low"`, `temperature: 0.2`, `seed: 7` (OpenAI) and `max_tokens: 512`
  (Anthropic); after clearing, none of the OpenAI members is sent and the Anthropic requests carry
  the runtime default `max_tokens: 8192`; the console itself never
  appears as a sender of inference requests; Runtime Agent ids and Endpoint URLs stay unchanged;
  each edit is one commit.

#### AC-MODEL-17 A Helm upgrade fails if it would remove a used model or a field with a value
*Trace:* FR-056, FR-144, Q-42 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (A-42 accepted: the upgrade fails; inputs §19.4). Revised r7 third set (an "option" includes an allowed value of a field — Design default (r7, not a product-owner decision), §9 I-38).*
*Revised 2026-12-12 r9 (inputs §21.8): MVP — Given Model `fable` (model `claude-fable-5-2`, AC-MODEL-01) and a Model
`ttl-1h` (Anthropic `stub-1`, `cacheTTL: 1h`) created by the harness, and no Model with a value for
`promptCaching`; variant M (m1)–(m4) of §4.1 (Anthropic): (m1), (m2) and (m4) fail naming the Model and the
model, field or allowed value still in use, the release and Models unchanged; (m3) succeeds and
`promptCaching` is no longer shown in the Anthropic Model form. The OpenAI text below ((m1'), (m2'),
(m4') of §4.1) is a **Post-MVP clause**.*
- **Given** Ready Models `oai-high` (`reasoningEffort: high`) and `oai-plain` (model `stub-o2`)
  used by `at-oai`, and no Model with a value for the Anthropic field `promptCaching` (after AC-MODEL-16)
- **When** the operator runs `helm upgrade` with install variant M (§4.1): (m1) the model list
  without `stub-o2`; (m2) the OpenAI field set without `reasoningEffort`; (m3) the Anthropic field
  set without `promptCaching`; (m4) the `reasoningEffort` allowed values without `high`
- **Then** (m1), (m2) and (m4) fail: `helm upgrade` exits with an error naming the Model and the
  model, field or allowed value that is still in use, and the release, the Models and their Runtime Agents are
  unchanged; (m3) succeeds and `promptCaching` is no longer shown in the Anthropic Model form.

#### AC-MODEL-18 Inference calls are not routed through agentgateway
*Trace:* FR-053, FR-091, NFR-003, inputs §18.2 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** Ready Runtime Agents `at-beta-stub-a` (Anthropic mode) and `at-oai-oai-high` (OpenAI
  mode; *Post-MVP clause, 2026-12-12 r9, inputs §21.8:* the MVP runs the AC with `at-beta-stub-a`
  only)
- **When** each is called with `#script:answer ok`; the harness queries agentgateway's access logs
  and Tempo for the calls, lists the routing objects of the agentgateway instances, and compares
  `stub-llm`'s recorded source addresses with the Runtime Agent pods
- **Then** `stub-llm` recorded each inference request with a Runtime Agent pod as source and with
  the API key injected by the runtime from the Model's runtime configuration; agentgateway logged
  no inference request (only the inbound A2A call and, if any, egress probes); the trace shows the
  model call as a span of the Runtime Agent with no agentgateway span in between; no agentgateway
  route, backend or policy refers to a Model or to the `stub-llm` endpoint.

#### AC-MODEL-19 Changing the provider asks for confirmation before erasing entered values
*Trace:* FR-057, UC-3 (2c), UI-19 · *Priority:* Post-MVP (was MVP-must; 2026-12-12 r9, inputs §21.7, §21.8: with Anthropic as the only MVP provider no provider change exists) · *Verify:* automated e2e
*New 2026-12-11 r7 (inputs §19.4).*
- **Given** `alice` edits a disposable copy of `oai-high` (`reasoningEffort: high`,
  `temperature: 0.2`)
- **When** she changes the provider to Anthropic and cancels the confirmation; then changes it
  again and confirms, selects model `stub-1` and saves
- **Then** before any value is erased the form asks for confirmation; after cancelling, the
  provider is still OpenAI and both values are unchanged; after confirming, the save stores the
  Anthropic Model without `reasoningEffort` (one commit).

#### AC-MODEL-20 The provider-specific fields are defined in the Helm chart, not hard-coded
*Trace:* FR-056, FR-141, NFR-010, UI-19, inputs §19.4 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
*New 2026-12-11 r7 (inputs §19.4).*
*Revised 2026-12-12 r9 (inputs §21.7, §21.8): the MVP checks the provider-independent fields and the Anthropic row
(and, under variant F, the Anthropic form without `promptCaching`); the MVP chart defines no Bedrock or
OpenAI fields. The Bedrock and OpenAI parts below are a **Post-MVP clause**.*
- **Given** the chart's default values and `research/kagent-modelconfig.md` (kagent @ f5926c88);
  install variant F (§4.1: the installer removed `promptCaching` from the Anthropic fields and `seed` from
  the OpenAI fields)
- **When** the default field definitions are compared with the research file; and under variant F
  `alice` opens the Anthropic and OpenAI Model forms
- **Then** per provider the chart defines exactly the fields of the FR-056 table (Anthropic:
  `baseUrl`, `maxTokens`, `promptCaching`, `cacheTTL` (*2026-12-14, owner B2:* `temperature`, `topP`, `topK` not shipped); Bedrock:
  `region`, `additionalModelRequestFields`, `promptCaching`, `cacheTTL`, `guardrail.identifier`,
  `guardrail.version`, `guardrail.trace`, `readTimeout`, `connectTimeout`; OpenAI: `baseUrl`,
  `organization`, `temperature`, `maxTokens`, `maxCompletionTokens`, `topP`, `frequencyPenalty`,
  `presencePenalty`, `seed`, `n`, `timeout`, `reasoningEffort`, `apiFormat`) with the types,
  allowed values and defaults of the research file, except that Anthropic `maxTokens` has no
  default and its input starts blank (*revised 2026-12-12 r8, inputs §20.19*); under variant F
  the removed fields are not shown and all other fields are.

### 5.6 Prompt CRUD and chaining (AC-PROMPT)

#### AC-PROMPT-01 User creates a Prompt
*Trace:* UC-6, FR-060 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-12 r8 (inputs §20.16: a Prompt has no format field).*
- **Given** `bob`
- **When** he creates Prompt `at-p1` with name, description and text
- **Then** the permission checkboxes are shown unticked and greyed out; the form offers no format
  (markdown / plain) choice; one commit naming `sub-bob` is made and the committed Prompt has no
  `format` field; `at-p1` appears in every user's Prompt picker.

#### AC-PROMPT-02 Prompt size limit 64 KiB
*Trace:* FR-060, UC-6 (1a), inputs §18.8 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he saves (UI and API) Prompts of exactly 65 536 bytes and of 65 537 bytes (UTF-8, incl.
  one text whose 65 537th byte falls inside a multi-byte character), and updates `p-base` to
  65 537 bytes
- **Then** the 65 536-byte Prompt is accepted; every text over 65 536 bytes is rejected with a size
  error naming the 64 KiB limit and not committed; `p-base` is unchanged.

#### AC-PROMPT-03 Duplicate Prompt name
*Trace:* UC-6 (3a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-base` exists
- **When** `bob` creates another Prompt named `p-base`
- **Then** an error is returned; no commit.

#### AC-PROMPT-04 Editing a shared Prompt updates all referencing Runtime Agents
*Trace:* UC-17, FR-066 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-066 (pick-up without another change, `09` group B)~~ — *answered 2026-12-14 G1 (SP-18): picked up without another change, by new conversations* · ~~*Pending owner decision (2026-12-14 G1):* `09` A-67~~ — *answered 2026-12-14 (`00` §26.3 item 2): a Prompt edit reaches new conversations only*
*Revised 2026-12-11 r7 ("Used by" count removed: not requested; no timing parameter).*
- **Given** `p-style` is used by `at-alpha` (2 Runtime Agents) and Worker `at-gamma` (1 Runtime
  Agent)
- **When** `bob` changes `p-style`'s text to `STYLE-V2` and saves
- **Then** one commit is made; once the runtime has picked up the change (FR-066, spike) the
  effective system prompt of all 3 Runtime Agents contains `STYLE-V2` and not the old text for
  conversations started after the change; a conversation of `at-alpha` opened before the edit
  keeps the old text (`09` A-67).

#### AC-PROMPT-05 Chain rendering order
*Trace:* FR-062, FR-063, UC-7 (step 2) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 third set (each item is followed by a newline, `00` §19.6 Q-48).*
- **Given** `at-alpha` with chain `[p-base, inline "INLINE-1", p-style]` and no GitRepositories
- **When** `at-alpha-stub-a` is invoked with `#script:echo-system`
- **Then** the effective system prompt contains the three texts in exactly that order and nothing
  else from the chain; each of the three texts is followed by a newline (Q-48).

#### AC-PROMPT-06 Reordering the chain
*Trace:* FR-062, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (preview clause removed, FR-065).*
- **Given** `at-alpha` as above
- **When** `bob` drags `p-style` to the first position and saves
- **Then** one commit is made; after sync the effective system prompt order is `p-style`,
  `p-base`, `INLINE-1` for both Runtime Agents.

#### AC-PROMPT-07 Rendered preview (withdrawn)
Withdrawn (2026-12-11 r7: not requested — rendered preview, FR-065)

#### AC-PROMPT-08 Duplicate Prompt in a chain (withdrawn)
Withdrawn (2026-12-11 r7: not requested — duplicate-Prompt warning, FR-064)

#### AC-PROMPT-09 Rendered prompt size limit (withdrawn)
Withdrawn (2026-12-11 r7: not requested — rendered-prompt size cap, FR-067, A-26)

#### AC-PROMPT-10 Prompt text is never interpreted as a template
*Trace:* FR-063 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-template-literal` and an inline segment `{{ .AgentTemplateName }}`
- **When** both are chained into Worker `at-literal` and it is invoked with `#script:echo-system`
- **Then** after the Synced/Ready wait the effective system prompt contains both texts byte for
  byte (no substitution, no include, no error).

#### AC-PROMPT-11 Prompts cannot reference Prompts (withdrawn)
Withdrawn (2026-12-11 r7: not requested — prompt nesting rule, FR-061, A-26)

### 5.7 Worker CRUD and fan-out (AC-WORKER)

#### AC-WORKER-01 Create a Worker and fan out to Runtime Agents
*Trace:* UC-7, FR-070, FR-071, UI-7, inputs §4, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (no Worker status, A-28).*
- **Given** `bob` opens Workers → New
- **When** he enters name `at-fan`, chain `[p-base]`, Models `stub-a`, `stub-b`, `haiku`,
  Connection `echo-a-items`, GitRepository `gh-test-ro`, Endpoint subscription `ep-bearer`, and
  saves
- **Then** before saving the form lists `at-fan-stub-a`, `at-fan-stub-b`, `at-fan-haiku`;
  exactly one commit is made; after sync the Worker page shows one row per
  Runtime Agent with its Endpoint URLs (AC-INVOKE-13); the cluster contains
  exactly three runtime agent objects with those names and no other runtime agent derived from
  `at-fan`; each answers an agent call using its own Model (`stub-llm` records requests from the
  two stub Runtime Agents with their own `maxTokens` as `max_tokens`).

#### AC-WORKER-02 Worker name validation
*Trace:* FR-030, FR-072, inputs §4, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (no name length policy, A-22).*
- **Given** `bob`
- **When** he tries names `a`, `w1`, `my-worker-2` (accepted), and `My-Worker`, `my_worker`, `-w`,
  `w-`, `wörker`, `a.b`, `a b`, empty (rejected)
- **Then** accepted names save; rejected names show validation in the UI and are rejected by the
  API (4xx, no commit) even when the UI is bypassed; a name for which a derived Runtime Agent id
  `<worker-name>-<model-name>` would not be a valid Kubernetes name is rejected naming that id.

#### AC-WORKER-03 Worker names are unique
*Trace:* FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` exists
- **When** `carol` creates another Worker named `at-alpha`
- **Then** it is rejected; no commit.

#### AC-WORKER-04 Names are immutable (withdrawn)
Withdrawn (2026-12-11 r7: not requested — immutable names, FR-032, A-22; renaming is Q-47)

#### AC-WORKER-05 Runtime Agent name collision
*Trace:* FR-072, UC-7 (5a), Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Models `c` and `b-c` and Worker `at-a-b` with Model `c` (Runtime Agent `at-a-b-c`)
- **When** `bob` saves Worker `at-a` with Model `b-c`
- **Then** the save is rejected naming `at-a-b-c`; no commit.

#### AC-WORKER-06 Zero Models: warning, save, no Runtime Agents
*Trace:* UC-8, UC-18 (1a), FR-073, UI-8, UI-17, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` fills a new Worker `at-zero` with a subscription to `ep-open` and no Models
- **When** he clicks Save
- **Then** the warning "No Models selected — this Worker will have no runnable agents." is shown
  with Save anyway / Cancel; Cancel returns to the form with no commit; Save anyway commits; the
  Worker has zero Runtime Agents (none in the cluster) and keeps its `ep-open` subscription; the
  Worker page shows no Endpoint URLs and repeats the explanation; an agent call to
  `<internal base URL>/ep-open/at-zero-stub-a` returns 404 at the Inbound Auth Proxy.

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
- **Then** one commit; after sync `at-beta-stub-b` no longer exists in the cluster or on the Worker
  page, its Endpoint URLs are no longer shown, and agent calls to its former Endpoint URLs on
  `ep-open` and `ep-bearer` return 404 at the Inbound Auth Proxy.

#### AC-WORKER-09 Removing all Models
*Trace:* UC-8, FR-073, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with one Model
- **When** `bob` removes it and confirms the warning
- **Then** its Runtime Agent is removed after sync and AC-WORKER-06's zero-Model behaviour holds.

#### AC-WORKER-10 Other edits update all Runtime Agents in one commit
*Trace:* FR-074, FR-022, FR-177 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with two Runtime Agents
- **When** `bob` changes the chain, a Connection and the Endpoint subscriptions (adds `ep-open`)
  in one save
- **Then** exactly one commit; both Runtime Agents reflect all changes after sync (effective
  system prompt, egress probe, and agent calls succeed at their new Endpoint URLs on `ep-open`).

#### AC-WORKER-11 Connections, GitRepositories and Endpoints in the Worker form
*Trace:* UI-7, FR-070, FR-105, FR-111, FR-177, FR-186 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` edits `at-hook`
- **When** he opens the Connections, GitRepositories and Endpoints pickers
- **Then** the Connections picker offers outbound Connections only, with no inbound option; the
  GitRepositories picker is separate and shows remote URLs; the Endpoints picker lists every
  Endpoint with its type, the invocation modes the type serves (`open`, `bearer-token`: async,
  sync, sync-streaming; `webhook`: async only) and its enabled sides, marks `ep-off` as disabled
  and greys out `ep-locked` (adminConnect).

#### AC-WORKER-12 Conflicting edit fails on the git merge
*Trace:* FR-034, UI-14, Q-16 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (inputs §19.5, A-31: edit conflicts use git only; replaces the `409`
stale-version check).*
- **Given** `bob` and `carol` load `at-alpha`; both pages were read at the same GitOps commit `C0`
- **When** `bob` changes the description and saves; then `carol` changes the description to a
  different text and saves
- **Then** `bob`'s save produces one commit (branched from `C0`, merged; the branch head is now
  `C1`); `carol`'s save fails with an error that names the conflict detected (the Worker's
  manifest), the commit of her change and the commit it attempted to merge into (`C1`); the
  branch the console works on contains `bob`'s change and not `carol`'s; no object version or ETag
  is sent with either request. *(r7 third set; Design default (r7, not a product-owner decision),
  D-Q-47)* When `carol` instead adds Prompt `p-tmp` to `at-alpha`'s chain while `alice` deletes the
  then unused `p-tmp` in a concurrent save that lands first, the merge is clean but the merged state
  violates referential validation: `carol`'s save fails naming the violated rule, her change commit
  and the target commit, and nothing is pushed.

#### AC-WORKER-13 Referential validation
*Trace:* FR-035, UC-7 (7b) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has a Worker form open with `at-p-tmp` selected
- **When** `carol` deletes `at-p-tmp` (unreferenced at that time) and `bob` saves; and an API
  request references a non-existent Model
- **Then** both saves are rejected naming the missing object; no commit.

#### AC-WORKER-14 Degraded status (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-WORKER-15 Single harness from the Helm values
*Trace:* FR-070, FR-071, FR-077, FR-103, FR-141, UI-7, inputs §14.5, inputs §15.5 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `bob` creates Worker `at-harness` (Models `stub-a`, `haiku`)
- **When** it is saved and synced, and `bob` and `alice` open it
- **Then** the Worker page does not show the harness for either, and the console API has no
  harness field or endpoint (*revised 2026-12-16, `00` §34 item 1, adc-dqr.6.1 / adc-dqr.6.2: was
  "shows the platform harness read-only"; E38 withdrawn*); the generated runtime agent objects of both
  Runtime Agents, and of every other Runtime Agent in the cluster, use the kagent harness with the
  digest-pinned image configured in the Helm values (§2.4) (cluster inspection); both answer agent
  calls.

#### AC-WORKER-16 (withdrawn)
Withdrawn (2026-12-10 r2: one harness for all Workers, set in the Helm values; no per-Worker
selection in the MVP, inputs §14.5, FR-077, Q-32. The single-harness behaviour is AC-WORKER-15.)

#### AC-WORKER-17 Default-AgentTemplate MCP tools and Skills appear in generated objects, not editable in the console
*Trace:* FR-070, FR-079, §1.4, inputs §13.2 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-11 r7 (no presets panel, A-16).*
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

#### AC-WORKER-18 Default-AgentTemplate presets are shown read-only (withdrawn)
Withdrawn (2026-12-11 r7: not requested — read-only presets panel, A-16)

#### AC-WORKER-19 Changing the default-AgentTemplate presets needs no console change
*Trace:* FR-079, FR-142, NFR-011 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the fixture install and Ready Workers `at-harness`, `at-beta`
- **When** the operator removes Skill `adc-test-skill` from the presets by `helm upgrade`
- **Then** after the upgrade the generated runtime templates of all Runtime Agents no
  longer contain the Skill and the Runtime Agents return to `Ready`; no console object is changed.
  *(Revised r7 third set; Design default (r7, not a product-owner decision), Q-56, FR-139:* the
  console, restarted by the upgrade, makes one commit with the regenerated manifests.)

#### AC-WORKER-20 The Worker has no invocation-mode setting
*Trace:* FR-070, FR-186, UC-7, UI-7, Q-40, inputs §16.3 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `bob` opens Workers → New and the edit form of `at-beta`; the console's OpenAPI
  document
- **When** he reviews the form, and sends a Worker update containing an extra field `mode: sync`
- **Then** the form and the API schema have no invocation-mode field; the update is rejected with
  400 (unknown field) and no commit; the same Runtime Agent `at-beta-stub-a` serves async, sync
  and sync-streaming calls on `ep-bearer` as chosen per request (AC-INVOKE-15…17).

#### AC-WORKER-21 One Runtime Agent per Model in the list
*Trace:* FR-071, FR-070, UC-7 (step 5), UI-7, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Models `alpha` and `beta`
- **When** `bob` creates Worker `review` with Models `alpha` and `beta`
- **Then** before saving the form lists exactly the Runtime Agent ids `review-alpha` and
  `review-beta`; after sync the cluster contains exactly those two runtime agent objects for
  `review`; the Worker page has one row for each; no other id (e.g., one containing a model id
  or a provider-specific field) is derived.

#### AC-WORKER-22 The Worker shows each Model's API URL and path with a note that these APIs are permitted
*Trace:* FR-058, FR-053, UI-7, UC-7 (step 5) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-11 r7 (inputs §19.3, A-30).*
- **Given** `at-real` (Models `haiku`, `sonnet`, API endpoint `https://api.anthropic.com`;
  *revised 2026-12-12 r9, inputs §21.8: was `at-oai`, OpenAI post-MVP*) and `at-alpha` (Models
  `stub-a`, `stub-b`, API endpoint `https://stub-llm.test`)
- **When** `bob` opens both Workers' pages and edit forms, and selects `fable` in a new Worker
  form
- **Then** next to each selected Model an informational message shows the URL and path set for
  that Model (exactly the Model's API endpoint) and a general note that these APIs are permitted
  for the Worker's agents; it is informational only (no control, no confirmation); after
  `alice` changes `stub-b`'s API endpoint to `https://stub-llm.test/v2`, `at-alpha`'s page shows the
  new value for `stub-b`.

#### AC-WORKER-23 Renaming keeps relations; URLs and Runtime Agent ids follow the new name
*Trace:* FR-036, FR-175, FR-071, FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-11 r7 third set (inputs §19.6 Q-47).*
- **Given** Worker `at-ren` (Model `stub-a`, Prompt `p-base`, Connection `echo-a-items`)
  subscribed to `ep-open`, reachable at `<internal-base>/ep-open/at-ren-stub-a`
- **When** `bob` renames `at-ren` to `at-ren2`; then tries to rename it to `at-alpha`
- **Then** the first rename makes one commit; the Worker keeps its Model, Prompt, Connection and
  subscription; its ConfigMap name and file path are unchanged and only its name label changes;
  after sync `<internal-base>/ep-open/at-ren2-stub-a` is served and the old URL returns `404`; the
  second rename is rejected (duplicate name) with no commit.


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

#### AC-EGRESS-02 Disallowed path is denied
*Trace:* FR-091, FR-092 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (deny log and metric removed, FR-152, FR-153).*
- **Given** `at-beta`
- **When** it probes `GET /secret/1` and `GET /itemsX` on `echo-a.test`
- **Then** both are denied (no record at `echo-origin`).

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
  injected credential; no request reaches it directly.

#### AC-EGRESS-06 Two Connections to one origin with different credentials per path
*Trace:* FR-093, FR-094, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with `echo-a-items` (`/items/**` → `echo-a-token`) and `echo-a-admin`
  (`/admin/**` → `echo-b-token`), both on `https://echo-a.test`
- **When** `at-alpha-stub-a` probes `GET /items/1` and `GET /admin/x`
- **Then** both are allowed; the `/items/1` record carries only `echo-a-token`, the `/admin/x`
  record carries only `echo-b-token`; no record carries both or the wrong one.

#### AC-EGRESS-07 A Worker without the Connection is denied
*Trace:* FR-091, FR-106, G-5 · *Priority:* MVP-must · *Verify:* automated e2e · *Spike done (2026-12-12 G1, SP-01, SP-02; was "Pending spike: FR-106"):* denied probes get 401 `authentication failed` at the egress gateway (no origin record); the agent cannot present another agent's token
*Revised 2026-12-11 r7 (FR-106 depends on a spike).*
*Revised 2026-12-14 (owner decision A6, `00` §25; SP-A6):* no gateway token — denied probes fail
inside the agent (the `echo-a-admin` Connection hostname does not resolve for `at-beta-stub-a`;
`at-nocon-stub-a` has no EgressPolicy grant) and leave no origin record; the 401 expectation is
withdrawn. "The same agent-visible address" is `echo-a-admin`'s per-Connection URL.
- **Given** `at-alpha` has `echo-a-admin`; `at-beta` has only `echo-a-items`; `at-nocon` has none
- **When** `at-beta-stub-a` probes `GET /admin/x` (using the same agent-visible address that
  `at-alpha` uses) and `at-nocon-stub-a` probes `GET /items/1`, while `at-alpha-stub-a` probes
  `GET /admin/x`
- **Then** the probes of `at-beta-stub-a` and `at-nocon-stub-a` are denied and that of
  `at-alpha-stub-a` is allowed.

#### AC-EGRESS-08 The agent never sees Connection secrets
*Trace:* FR-094, NFR-001, NFR-003, G-4 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** AC-EGRESS-01…07 have run
- **When** the harness (a) canary-scans every request recorded by `stub-llm`, (b) inspects the
  Runtime Agent pods of `at-alpha` and `at-beta` (spec, env, mounted volumes, in-pod files), and
  (c) makes the agent send its own `Authorization: Bearer fake` on an allowed probe
- **Then** (a) and (b) are clean; in (c) `echo-origin` records the injected credential, not
  `fake`.

#### AC-EGRESS-09 Rules are optional: default allow without rules, default deny with rules; each origin's own credential
*Trace:* FR-092, FR-094, FR-090 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-16 (inputs §31): the title said "one credential for every origin"; each origin
now carries its own credential.*
*Reinstated 2026-12-11 r7 third set (inputs §19.6 Q-49).* *Rewritten 2026-12-12 round 8 (inputs
§20.5): the former "most specific rule wins" criterion (Prefix `/items` → `echo-a-token`, Prefix
`/items/special` → `echo-b-token`, Exact `/items/x` → `echo-c-token`) is withdrawn — rules carry no
credential and there is no exact match.*
- **Given** Connection `at-spec` with two origins: `open` → `https://echo-c.test` with **no
  rules** and credential `echo-a-token` (Bearer), and `ruled` → `https://echo-b.test` with one
  rule `GET /items` and credential `echo-b-token` (Bearer) (*2026-12-16, inputs §31; r8: one
  credential `echo-a-token` on the Connection*); used by Worker `at-spec-w`
- **When** `at-spec-w`'s Runtime Agent probes `DELETE` and `GET` on `open` paths `/anything/1`
  and `/`, and `GET /items/1`, `GET /items`, `GET /admin` and `POST /items` on `ruled`; then
  `alice` deletes the only rule of `ruled` and, after sync, the agent probes `GET /admin` on
  `ruled` again
- **Then** every `open` probe is allowed; on `ruled` `GET /items/1` and `GET /items` are allowed
  and `GET /admin` and `POST /items` are denied (no record); after the rule is deleted `GET /admin`
  is allowed; every allowed record on `open` carries `Authorization: Bearer <echo-a-token
  canary>` and every allowed record on `ruled` `Authorization: Bearer <echo-b-token canary>`, each
  and no other credential (*2026-12-16; r8: `echo-a-token` on either origin*).

#### AC-EGRESS-10 Ambiguous overlap across a Worker's Connections is rejected (withdrawn)
Withdrawn (2026-12-11 r7: not requested — rejection of overlapping Connections, A-17)

#### AC-EGRESS-11 Malformed rules within a Connection
*Trace:* UC-4 (2a, 2b), FR-090, FR-205, FR-206, UI-43 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (ambiguous-rule case removed: not requested).* *Revised 2026-12-12 round 8
(inputs §20.4, §20.5): cases (d)–(f) and the form check added; rules are named by origin and
position, since they have no name.*
- **Given** `alice` edits a Connection
- **When** she saves (a) a path rule `items/**` without leading slash or an invalid pattern, (b) an
  invalid method `FETCH`, (c) an origin with a path, (d) an origin `http://echo-a.test` sent through
  the API, (e) a rule path `/items/` (trailing slash), (f) a rule carrying `name`, `pathMatch: Exact`
  or its own `credentialBinding` sent through the API
- **Then** each save is rejected with an error naming the origin and the rule's position (for
  origin errors, the origin); no commit; the rule ids are not shown in the error or anywhere on the
  form; the form offers per origin only a path prefix and methods per rule (no rule name, no
  match type, no per-rule credential) and one credential for the whole Connection (*revised
  2026-12-16, inputs §31:* an optional credential section in each origin card, none for the whole
  Connection).

#### AC-EGRESS-12 A Connection must have an effect (withdrawn)
Withdrawn (2026-12-11 r7: not requested — "Connection has no effect" rule)

#### AC-EGRESS-13 Connection changes propagate to running Runtime Agents
*Trace:* FR-101 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`'s probe `DELETE /items/42` is denied
- **When** `alice` adds `DELETE /items/**` to `echo-a-items` (without touching `at-beta`)
- **Then** after sync the probe is allowed; after she removes the rule again it is
  denied again.

#### AC-EGRESS-14 Removing a Connection from a Worker revokes access
*Trace:* FR-091, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` can reach `/admin/x`
- **When** `bob` removes `echo-a-admin` from `at-alpha`
- **Then** after sync the probe is denied for both Runtime Agents of `at-alpha`.

#### AC-EGRESS-15 Credential injection methods
*Trace:* FR-090 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Connections binding a Credential as `Authorization: Bearer`, as a custom header
  `X-Api-Key`, and as `Authorization: Basic {{value}}` with a Credential whose value is the
  already-encoded `user:password` (*r7 third set:* values are injected exactly as stored; no
  `basic` encoding, Design default (r7, not a product-owner decision), DM-Q-24)
- **When** each is probed
- **Then** `echo-origin` receives the correctly formatted header for each.

#### AC-EGRESS-16 A Connection is outbound only
*Trace:* FR-105, FR-090, UC-4, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `alice` opens Connections → New, the console's OpenAPI document, and Worker `at-beta`
  (Connection `echo-a-items`)
- **When** she reviews the form and sends a Connection create containing an extra `inbound` or
  `webhook` member; and `hook-sender` sends a validly signed request to
  `<internal base URL>/echo-a-items/at-beta-stub-a`
- **Then** the form and schema have no inbound fields; the create is rejected with 400 (unknown
  field) and no commit; the request returns 404 (no Endpoint named `echo-a-items`) and causes no
  run.

#### AC-EGRESS-17 Egress is authorized per Runtime Agent with a gateway token the agent never sees (withdrawn)
Withdrawn (2026-12-11 r7: not requested — gateway-token mechanism (design ahead of the FR-106 spike); per-Runtime-Agent authorization is AC-EGRESS-07)

### 5.9 GitRepository (AC-GITREPO)

#### AC-GITREPO-01 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository has no variants; creation is AC-GITREPO-14, inputs §14.3,
FR-110.)

#### AC-GITREPO-02 One valid HTTPS remote URL; `.git` optional
*Trace:* UC-5 (2b), FR-110, FR-213, FR-216 · *Priority:* MVP-must · *Verify:* automated e2e
*Rewritten 2026-12-12 r8 (inputs §20.4, §20.6, §20.8, §20.10): the former criterion "remote URL
must match the Connection origin" (form with origin `https://github.com`, remote
`https://gitlab.example.com/x/y.git` → validation error) is withdrawn — there is no separate
origin (UC-5 2a withdrawn).*
- **Given** `alice` on GitRepositories → New
- **When** she saves, one at a time, remote URLs `github.com/<test-org>/adc-acceptance-fixture`
  and `github.com/<test-org>/adc-acceptance-fixture.git` (names `at-url-a`, `at-url-b`), and then
  `github.com` (no path), `github.com/<test-org>/x?y=1` and, through the API,
  `http://github.com/<test-org>/x`
- **Then** `at-url-a` and `at-url-b` are each committed (a URL without `.git` is accepted; both
  names are accepted although both remotes have the same repository name); each of the other
  three is rejected with a validation error naming the remote URL; no commit for them.

#### AC-GITREPO-03 Clone instructions in the effective system prompt
*Trace:* FR-063, FR-102, FR-112, inputs §11, inputs §14.3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (preview clause removed, FR-065; A-27 accepted).*
- **Given** Worker `at-git` with chain `[p-base]` and GitRepositories `gh-test-ro` and `gh-test-rw`
- **When** `at-git-stub-a` is invoked with `#script:echo-system`
- **Then** the effective system prompt contains, after the chain, one system-generated section per
  GitRepository that names its remote URL and instructs to obtain an up-to-date clone (default
  branch from `origin/HEAD`) through the egress path before working; both sections have the same
  form (no per-repository variant, no branch name to use). *(Revised 2026-12-12 r8, inputs
  §20.9, §20.10:)* the sections name the clone directories `<clone root>/gh-test-ro` and
  `<clone root>/gh-test-rw` (`<clone root>` = the Helm value, FR-215) — different directories
  although both remotes have the same repository name.

#### AC-GITREPO-04 Instructions follow the GitRepository list
*Trace:* FR-112, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-ro`
- **When** `bob` adds `gh-test-rw`, then removes `gh-test-ro`
- **Then** after each sync the effective system prompt contains exactly one instruction block per
  attached GitRepository.

#### AC-GITREPO-05 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository variants are removed, inputs §14.3; git access following
the egress rules is AC-GITREPO-15.)

#### AC-GITREPO-06 (withdrawn)
Withdrawn (2026-12-10 r2: Workers do not get their own branches, inputs §14.2; pushing with
push-allowing rules is AC-GITREPO-15.)

#### AC-GITREPO-07 (withdrawn)
Withdrawn (2026-12-10: the console does not enforce branch names; enforcement is the admin's
responsibility via branch protection / token scope, inputs §13.9, FR-113. The reminder is
AC-GITREPO-11.)

#### AC-GITREPO-08 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository variants are removed, inputs §14.3; API access to a git
provider is an ordinary Connection, AC-EGRESS.)

#### AC-GITREPO-09 The git token never reaches the agent
*Trace:* FR-094, FR-112 · *Priority:* MVP-must · *Verify:* automated e2e + inspection · *Spike done (2026-12-12 G1, SP-39; was "Pending spike: FR-217 Basic scheme"):* the egress gateway builds the Basic header (`06` §3.5); real GitHub end to end is `06` V-40
- **Given** AC-GITREPO-15 ran
- **When** the harness inspects the agent's git configuration, remote URLs and credential helper
  output in the pod, and canary-scans `stub-llm` records
- **Then** no GitHub token is present.

#### AC-GITREPO-10 Up-to-date clone with a real Model
*Trace:* FR-112, inputs §11 · *Priority:* MVP-should · *Verify:* automated e2e (retry ×3) / manual · *Spike done (2026-12-12 G1, SP-39; was "Pending spike: FR-217 Basic scheme"):* the egress gateway builds the Basic header (`06` §3.5); real GitHub end to end is `06` V-40
- **Given** `at-real` with `gh-test-ro`; the harness pushes a new commit to `main` of the fixture
  repo
- **When** `at-real-sonnet` is asked "What is the full SHA of the latest commit on the default
  branch of the repository you were told to clone?"
- **Then** the answer contains the new SHA.

#### AC-GITREPO-11 The GitRepository form reminds the admin
*Trace:* UC-5 (step 3), FR-113, UI-18, Q-14, inputs §13.9 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (shown when configuring a GitRepository, FR-113; conditional display removed).*
*Revised 2026-12-12 r8 (inputs §20.11): the reminder also states that the token's scopes decide
whether the agent can push.*
- **Given** `alice` opens GitRepositories → New, and the edit form of `gh-test-ro`
- **When** she configures the GitRepository and saves
- **Then** the form shows a reminder to set branch protection rules in the repository and/or
  scope the token, stating that the console does not prescribe or enforce branch names (*r8:*
  and that the token's scopes decide whether the agent can push); saving
  requires no acknowledgement and the console makes no change to the repository's branch rules
  (GitHub ruleset unchanged).

#### AC-GITREPO-12 (withdrawn)
Withdrawn (2026-12-10 r2: Workers do not get their own branches and the console prescribes no
branch names, inputs §14.2; FR-113.)

#### AC-GITREPO-13 Agents can use `curl`, `jq` and `git`
*Trace:* FR-103, FR-077, FR-102, FR-112, Q-38, inputs §15.5 · *Priority:* MVP-must · *Verify:* automated e2e · *Spike done (2026-12-12 G1, SP-39; was "Pending spike: FR-217 Basic scheme for the clone step"):* Basic is built by the egress gateway (`06` §3.5); `curl` / `jq` come from the project's harness image (the stock image has neither, SP-02)
- **Given** Worker `at-tools` on the platform harness (fixture harness image) with Model `stub-a`,
  GitRepository `gh-test-ro` and Connection `echo-a-items`
- **When** one agent call runs the scripted tool-use sequence `#script:sh curl --version`,
  `#script:sh jq --version`, `#script:sh git --version`, `#script:http GET echo-a-items /items/5`,
  `#script:sh curl -s <agent-visible address of echo-a-items>/items/6 | jq -r .ok` and
  `#script:git clone gh-test-ro`
- **Then** `stub-llm` records tool results showing exit code 0 for the three version commands,
  status 200 for the `curl` request, `true` printed by `jq`, and a successful clone whose `HEAD` SHA
  equals GitHub's `main` SHA; `echo-origin` recorded `GET /items/5` and `GET /items/6` with the
  injected `echo-a-token`; GitHub served the clone through the egress path (egress log).

#### AC-GITREPO-14 Admin creates a GitRepository as a single-remote Connection
*Trace:* UC-5, FR-110, FR-111, FR-213, FR-214, FR-215, FR-217, UI-18, inputs §2, inputs §14.3, inputs §20.6–§20.12 · *Priority:* MVP-must · *Verify:* automated e2e
*Rewritten 2026-12-12 r8 (inputs §20.6–§20.12, §20.21; was "as a thin shell over a
Connection"). Superseded r2–r7 criterion kept below for history.*
- **Given** `alice` opens GitRepositories → New
- **When** she enters name `at-repo` and the remote URL of `adc-acceptance-fixture`, chooses
  credential `github-ro-token`, then switches the scheme selector through Bearer, Custom header
  and Basic, enters username `x-access-token`, and saves
- **Then** the form offers no origins, rules, methods, clone-directory, variant, access-mode or
  branch field; the hint "GitHub → Basic, username `x-access-token`; GitLab → Basic, username
  `oauth2` (or Custom header `PRIVATE-TOKEN`); Bitbucket Cloud → Basic, username `x-token-auth`"
  is shown next to the selector; Basic shows a Username field, Custom header shows header name
  and format, Bearer shows neither; nothing was auto-filled from the URL; one commit adds
  `at-repo` with exactly `url` and `auth {credentialRef, scheme: basic, username:
  x-access-token}` plus flags and description (no `egress`, no `cloneInstructions`); it is
  selectable in the Worker GitRepositories picker (separate from Connections).

*Superseded (r2–r7):*
- **Given** `alice` opens GitRepositories → New
- **When** she enters name `at-repo`, remote URL of `adc-acceptance-fixture`, origin
  `https://github.com`, git fetch rules and Credential binding `github-ro-token`, and saves
- **Then** one commit adds it; its fields are exactly the Connection fields
  (origin, egress rules, Credential bindings — editable as for any Connection) plus the remote
  URL; the form offers no variant, access-mode or branch field; it is selectable in the Worker
  GitRepositories picker (separate from Connections).

#### AC-GITREPO-15 Git access follows the derived egress and the token's scopes
*Trace:* FR-110, FR-091, FR-094, FR-112, FR-113, FR-214, FR-217 · *Priority:* MVP-must · *Verify:* automated e2e · *Spike done (2026-12-12 G1, SP-39; was "Pending spike: FR-217 Basic scheme"):* the egress gateway builds the Basic header (`06` §3.5); real GitHub end to end is `06` V-40
*Rewritten 2026-12-12 r8 (inputs §20.7, §20.11, §20.12; was "Git access follows the egress
rules"): the fixtures differ only in their token (read-only / read-write); the egress is the same
derived GET + POST egress for both. Superseded: "`gh-test-ro` (fetch rules) … the push of
`at-git-ro` is denied" by the gateway.*
- **Given** Worker `at-git-ro` with `gh-test-ro` (read-only token) and Worker `at-git-rw` with
  `gh-test-rw` (read-write token), both on the private repository
- **When** each stub script runs `#script:git clone <repo>` and then `#script:git push <repo>
  at-<run-id>-<n>` (a branch name chosen by the test, not by the console), and then
  `#script:http GET` on `<agent-visible address of the repository's origin>/<test-org>/other-repo/info/refs`
- **Then** both clones succeed with `HEAD` equal to GitHub's `main` SHA; the push of `at-git-ro`
  reaches GitHub and is refused **by GitHub** (no branch created); the push of `at-git-rw`
  creates the branch on GitHub; the request outside the remote URL's path is denied by the
  egress path; no branch name was suggested or enforced by the console.

### 5.10 Inbound webhook on Connections (AC-HOOK) — withdrawn

Withdrawn as a whole (2026-12-10 r2): a Connection is outbound only and inbound calls arrive at
Endpoints (inputs §14.1; FR-095…FR-100 and FR-104 withdrawn). Still-valid behaviour is re-homed to
AC-ENDPOINT (§5.20); each entry below names its replacement.

#### AC-HOOK-01 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; valid webhook
deliveries on a `webhook` Endpoint: AC-ENDPOINT-10.)

#### AC-HOOK-02 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; bad signatures on
a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-03 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; missing
signatures on a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-04 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; tampered bodies
on a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-05 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; the request path
names the Runtime Agent; there is no separate inbound identifier (FR-175, AC-ENDPOINT-09).)

#### AC-HOOK-06 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; there is no Helm
default inbound identifier; the Endpoint name is part of the URL (FR-141, FR-175).)

#### AC-HOOK-07 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; there is no Helm
default inbound identifier (FR-141, FR-175).)

#### AC-HOOK-08 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; unknown targets
on Endpoints: AC-ENDPOINT-08.)

#### AC-HOOK-09 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; oversize payloads
on Endpoints: AC-ENDPOINT-26, itself withdrawn r7 third set.)

#### AC-HOOK-10 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; unavailable
Runtime Agents behind Endpoints: AC-ENDPOINT-27.)

#### AC-HOOK-11 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; rate limiting of
authentication failures: AC-ENDPOINT-28.)

#### AC-HOOK-12 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; `webhook`
Endpoints verify an HMAC signature only (FR-172); a static secret header is not a type.)

#### AC-HOOK-13 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; the request path
names exactly one Runtime Agent, no fan-out (inputs §15.1): AC-ENDPOINT-09.)

#### AC-HOOK-14 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; Endpoint
configuration reload: AC-ENDPOINT-24.)

#### AC-HOOK-15 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; `webhook`
Endpoints serve async only and the Worker has no mode (inputs §15.2, §16.3): AC-ENDPOINT-10,
AC-ENDPOINT-14.)

#### AC-HOOK-16 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; handling by the
Inbound Auth Proxy, not the console: AC-ENDPOINT-25.)

#### AC-HOOK-17 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; 404 vs 401 on
Endpoints: AC-ENDPOINT-17.)

### 5.11 Agent calls and Endpoint URLs, outside the console (AC-INVOKE)

The console is purely for setup and does not invoke agents or keep
invocation history (inputs §13.6). AC-INVOKE-01…11 (console invocation) are withdrawn. The area
verifies the Endpoint URLs the console shows (inputs §15.1, §15.3) and, through A2A 1.0 agent calls
made by the test harness as an external caller (§2.3), that the configuration the console generates
makes the Inbound Auth Proxy → agentgateway → kagent controller → Runtime Agent path (FR-088,
inputs §18.3) work in each invocation mode, chosen per request (inputs §16.3, §17, §18.9). Endpoint types, authentication, subscriptions and rejections are
AC-ENDPOINT (§5.20).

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
Withdrawn (2026-12-10: no invoke panel. The not-ready display of the Endpoint URL is part of
AC-INVOKE-13, UC-18 1e.)

#### AC-INVOKE-09 Egress denial during an invocation is visible
Withdrawn (2026-12-10: no console invocation result. The telemetry part is AC-OBS-03.)

#### AC-INVOKE-10 Concurrency limit
Withdrawn (2026-12-10: FR-086 withdrawn; enforced by the proxy/runtime. Replaced by
AC-INVOKE-20.)

#### AC-INVOKE-11 Dropped stream
Withdrawn (2026-12-10: the console relays no streams.)

#### AC-INVOKE-12 The console keeps no invocation record
*Trace:* FR-130, FR-160, FR-182, UI-1, Q-17, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-11 r7 (audit stream removed, A-29).*
- **Given** the agent calls of AC-INVOKE-15…17 and the webhook deliveries of AC-ENDPOINT-10 ran
- **When** the GitOps repo log for the test window, the console's OpenAPI document and the UI are
  inspected
- **Then** no commit was caused by agent calls or webhook deliveries; the API has no invoke, chat
  or invocation-history endpoint; the UI has no invoke/chat panel and no Activity/Invocations
  section.

#### AC-INVOKE-13 Worker page shows Endpoint URLs per Runtime Agent and subscribed Endpoint
*Trace:* UC-18, UC-7 (postcondition), FR-078, FR-175, FR-180, FR-186, FR-189, UI-17, §5 matrix (Worker view Endpoint URLs) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (agent-card text and subscription hint removed, A-39; readiness and status
reason removed, A-28).*
- **Given** the fixture base URLs (§2.4); `at-alpha` (two Ready Runtime Agents, subscribed to
  `ep-bearer` with both sides enabled and to the disabled `ep-off`); `at-locked` (adminEdit set);
  `at-nosub` (no subscriptions)
- **When** `bob` and `alice` open each Worker page and get each Worker via the API
- **Then** for each Runtime Agent and subscribed Endpoint the page lists the Endpoint name, type,
  enabled sides and served modes (`ep-bearer`: async, sync, sync-streaming), the
  internal URL `https://agents.int.adc.test/ep-bearer/<worker-name>-<model-name>` and the external
  URL `https://agents.adc.test/ep-bearer/<worker-name>-<model-name>` (e.g.
  `…/ep-bearer/at-alpha-stub-b`), each with a copy button that copies exactly that string; `ep-off`
  is listed as "disabled" with no URLs; no Worker-level invocation mode is shown; the API returns
  the same URLs; `bob` sees them for `at-locked` too; `at-nosub` shows no URLs; for `at-hook`'s
  URLs on `ep-hook` the page states "input only, async"; no text uses a pre-1.0 A2A method name.

#### AC-INVOKE-14 Endpoint URLs are composed from the Helm base URLs
*Trace:* FR-175, FR-141, UC-18, UI-17, UI-22, inputs §15.1, inputs §15.3, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a `helm upgrade` that sets the external base URL to `https://api.example.com` (with
  external ingress/DNS configuration for it; internal base URL unchanged); `alice` creates
  Endpoint `github` (type `webhook`, `internal` and `external` set); Models `alpha` and `beta`
  exist
- **When** `bob` creates Worker `review` with Models `alpha` and `beta`, subscribes it to `github`,
  and opens the Worker and the Endpoint `github`
- **Then** the external Endpoint URLs shown (UI and API, on the Worker and on the Endpoint) are
  exactly `https://api.example.com/github/review-alpha` and
  `https://api.example.com/github/review-beta`, and the internal ones
  `https://agents.int.adc.test/github/review-alpha` and `https://agents.int.adc.test/github/review-beta`;
  `https://api.example.com/github` alone is not shown as an agent address; the URLs of existing
  Workers reflect the new external base URL without any commit; after restoring the fixture value
  they revert.

#### AC-INVOKE-15 sync call through the Inbound Auth Proxy reaches the Runtime Agent
*Trace:* FR-088, FR-172, FR-180, FR-186, FR-189, UC-18 (step 3), UC-22, G-1, Q-41, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088, Q-41~~ — *resolved 2026-12-12 G1 (SP-32, SP-36; `09` group B)*
*Revised 2026-12-11 r7 (agent-card clause removed, A-39).*
- **Given** `at-alpha` with Ready Runtime Agents `at-alpha-stub-a`, `at-alpha-stub-b`, subscribed
  to `ep-bearer`
- **When** `a2a-caller` (not the console) sends an A2A 1.0 `SendMessage` without
  `configuration.returnImmediately` (header `A2A-Version: 1.0`) with `#script:answer SYNC-OK` to the
  bare internal Endpoint URL of `at-alpha-stub-b` on `ep-bearer` shown by the console, with
  `Authorization: Bearer <ep-bearer-token>`
- **Then** the response contains the complete answer `SYNC-OK`; `stub-llm` records the request
  from `at-alpha-stub-b` and none from `at-alpha-stub-a`; the trace of the call contains spans of
  the Inbound Auth Proxy, agentgateway and the Runtime Agent (served by the kagent controller); the
  console's request log/trace shows no request during the call.

#### AC-INVOKE-16 async call through the Inbound Auth Proxy
*Trace:* FR-088, FR-180, FR-186, FR-187, FR-189, UC-22 (step 3), Q-41, inputs §13.6, inputs §17 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-180 (`returnImmediately`), Q-41~~ — *resolved 2026-12-12 G1 (SP-32; `09` group B)*
*Revised 2026-12-11 r7 (no timing figure; whether kagent honours `returnImmediately` is a spike, A-40).*
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` sends `SendMessage` with `configuration.returnImmediately: true` and
  `#script:delay 30` then `#script:answer ASYNC-OK` to `at-beta-stub-a`'s bare Endpoint URL, polls
  `GetTask` (JSON-RPC on the same bare Endpoint URL, no task sub-path) with the same token, polls
  once without the token, repeats with `#script:fail`, and starts a third async task with
  `#script:delay 60` that it cancels with `CancelTask` on the same URL
- **Then** an A2A Task with its task ID is returned; the task progresses to completed and
  `GetTask` returns `ASYNC-OK`; the poll without the token returns 401; the `#script:fail` task
  ends in a failed state with a reason; the cancelled task ends in state canceled; all requests
  pass the Inbound Auth Proxy and agentgateway (traces).

#### AC-INVOKE-17 sync-streaming call through the Inbound Auth Proxy
*Trace:* FR-088, FR-180, FR-186, FR-189, UC-22 (step 3), Q-41, inputs §17 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088, Q-41~~ — *resolved 2026-12-12 G1 (SP-32, SP-36; `09` group B)*
*Revised 2026-12-11 r7 (no timing figure).*
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` sends an A2A 1.0 `SendStreamingMessage` with `#script:stream 10 500` to
  `at-beta-stub-a`'s bare Endpoint URL with the token
- **Then** an SSE stream is received whose events arrive incrementally as `stub-llm` emits them
  (not buffered into one burst at the end by the Inbound Auth Proxy or agentgateway) and which
  ends with a final event carrying the scripted answer.

#### AC-INVOKE-18 (withdrawn)
Withdrawn (2026-12-10 r2: callers are authenticated per Endpoint type, inputs §14.1, Q-31
superseded; replaced by AC-ENDPOINT-11, -12, -13 and -17.)

#### AC-INVOKE-19 (withdrawn)
Withdrawn (2026-12-10 r4: the Worker has no invocation-mode setting; the mode is chosen per
request, constrained by the Endpoint type, inputs §16.3; see AC-INVOKE-16, AC-ENDPOINT-14.)

#### AC-INVOKE-20 Concurrency limit on the call path (withdrawn)
Withdrawn (2026-12-11 r7: not requested — concurrency limit / `429`, A-18)

#### AC-INVOKE-21 The Inbound Auth Proxy cannot be bypassed
*Trace:* FR-088, NFR-003, `06` I-06-13 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a test pod in a non-platform namespace
- **When** it sends A2A requests directly to the agentgateway ingress Gateway `adc-ingress`
  (behind the proxy, `06` §6.1) and to the runtime's A2A listener for `at-beta-stub-a`, with a
  forged identity header
- **Then** the connections are refused or rejected and `stub-llm` receives nothing.

#### AC-INVOKE-22 (withdrawn)
Withdrawn (2026-12-10 r2: external callers use Endpoints with the `external` flag and the
Endpoint type's authentication, inputs §14.1, Q-31 superseded; see AC-ENDPOINT-06, AC-INST-10.)

#### AC-INVOKE-23 Missing base URL: the side cannot be selected; upgrade blocked while used
*Trace:* FR-141, FR-174, FR-144, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
*Reinstated 2026-12-11 r7 third set (inputs §19.6 Q-51; replaces the withdrawn base-URL policy).*
- **Given** install variant X (no external base URL) and, separately, the fixture install where
  `ep-hook` and `ep-bearer` have `External` set
- **When** on variant X `alice` opens the Endpoint form; on the fixture install the operator runs
  `helm upgrade` with variant M (m5) (external base URL removed)
- **Then** on variant X the `External` checkbox is greyed out and cannot be set, and the Endpoint
  pages show internal URLs only; the upgrade fails with an error naming `ep-hook` and `ep-bearer`,
  and the release and the Endpoints are unchanged.

### 5.12 GitOps storage (AC-GITOPS)

#### AC-GITOPS-01 One commit per change, with the acting user's identity
*Trace:* FR-131, FR-004, FR-160, NFR-050, inputs §6, G-3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (git history is the only attribution, A-29; commit format accepted, A-31).*
- **Given** the GitOps repo HEAD is recorded before each mutating action of the automated suite
  (create/update/delete of every kind, flag changes, Worker saves with three Models)
- **When** each action succeeds
- **Then** exactly one new commit exists per action and its message contains the actor's IdP
  subject (format: `05` §8.3, accepted 2026-12-11 r7, A-31); a failed or denied action adds no
  commit to the branch the console works on.

#### AC-GITOPS-02 Status progression (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-GITOPS-03 Every kind shows its status (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-GITOPS-04 ArgoCD unavailable (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-GITOPS-05 GitOps repo unavailable at runtime
*Trace:* FR-130, FR-131, UC-2 (4a) · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
*Revised 2026-12-11 r7 (audit entry removed, A-29).*
- **Given** a running console; the harness blocks network access to the git host (or revokes the
  git credential)
- **When** `bob` saves a Prompt and `alice` creates a Credential with a value
- **Then** both saves fail with an error naming the GitOps repo as unavailable; no secret/ESO entry
  is left for the Credential; no object appears changed; existing Runtime Agents keep working;
  after access is restored, the same saves succeed.

#### AC-GITOPS-06 Concurrent out-of-band commits are not overwritten (withdrawn)
Withdrawn (2026-12-11 r7: not requested — handling of out-of-band repo commits; what is done to the GitOps repo outside the console is out of scope, A-33, A-35)

#### AC-GITOPS-07 Out-of-band changes are picked up; missing flags get the kind defaults
*Trace:* FR-135, FR-145 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (A-43 accepted: out-of-band manifests without permission flags get the configured kind defaults).*
- **Given** the harness edits `p-base`'s text (in the `spec.yaml` key of its ConfigMap) directly in
  the GitOps repo, and commits a new Prompt `at-oob` and a new Connection `at-oob-conn` whose
  manifests carry no permission flags
- **When** the console refreshes
- **Then** `p-base` shows the new text; `at-oob` and `at-oob-conn` are listed with the configured
  kind defaults (shipped: Prompt both unset; Connection adminEdit set, adminConnect unset; r8:
  no adminRelate) and are governed by them (`bob` can edit `at-oob`; his update of `at-oob-conn` returns 403
  `adminEdit`).

#### AC-GITOPS-08 No other persistent store
*Trace:* FR-130 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the installed release
- **When** its workloads are inspected and all console pods are deleted
- **Then** the release has no PersistentVolumeClaims or databases of its own; after restart every
  object is identical (see AC-NFR-08).

#### AC-GITOPS-09 Configuration lives in Helm values
*Trace:* FR-130, FR-141, inputs §6 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the GitOps repo and the values file
- **When** they are compared
- **Then** installation configuration (e.g., internal/external base URLs, Endpoint ingress and DNS
  configuration, the harness and its image, default-AgentTemplate presets, Inbound Auth Proxy
  settings) appears only in the values file, not in the GitOps repo.

#### AC-GITOPS-10 Console objects are stored in git as labelled and annotated ConfigMaps
*Trace:* FR-130, FR-136, ADR-001, inputs §6, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (one console namespace; generated runtime manifests are checked by
AC-GITOPS-15, formerly AC-NEUT-01, `00` §19.5).*
- **Given** fixtures of all seven kinds created through the console
- **When** the harness parses every file under the console path of the GitOps repo outside
  `generated/`
- **Then** each object is one file `<kind-plural>/<id>.yaml` containing exactly one
  `apiVersion: v1`, `kind: ConfigMap` named `<kind>.<id>` in the console namespace, where `<id>`
  is the object's stable hidden id (*r7 third set, `00` §19.6 Q-47*), carrying the
  console kind in the annotation and the managed/kind/id/name labels, the schema-version annotation,
  and a single data key `spec.yaml` holding the object's fields, flags and associations (envelope
  per §2.4 / `05` §2.0; the exact keys are a test parameter, the ConfigMap-with-kind-annotation
  shape is decided); no file contains `uid`, `resourceVersion`, `managedFields` or status.

#### AC-GITOPS-11 The cluster holds the same ConfigMaps
*Trace:* FR-130, FR-135, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-GITOPS-10 and the objects synced by ArgoCD
- **When** the harness lists ConfigMaps in the console namespace with the managed label
- **Then** there is exactly one ConfigMap per console object, with `data` and the console labels
  and annotations identical to the git file; deleting a console object in the console removes the
  ConfigMap after sync; no console object exists in the cluster as any other kind.

#### AC-GITOPS-12 Status is never stored in git (withdrawn)
Withdrawn (2026-12-11 r7: A-28)

#### AC-GITOPS-13 Out-of-band cluster edits of console ConfigMaps are blocked (withdrawn)
Withdrawn (2026-12-11 r7: not requested — admission blocking of out-of-band cluster edits)

#### AC-GITOPS-14 Generated manifests follow out-of-band edits of console objects
*Trace:* FR-139, FR-136 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-11 r7 third set (Design default (r7, not a product-owner decision), Q-56).*
- **Given** Worker `at-alpha` and its generated runtime manifests in the GitOps repo
- **When** the harness commits an out-of-band change of Prompt `p-base`'s text (used by
  `at-alpha`) directly to git and restarts the console; then restarts it again without any change
- **Then** after the first restart the console makes one commit that changes exactly the generated
  manifests affected by `p-base`; after the second restart no commit is made.

#### AC-GITOPS-15 The GitOps repo contains console ConfigMaps and their generated runtime manifests
*Trace:* FR-130, FR-136, Q-15, ADR-001, ADR-002, inputs §13.11, inputs §19.5 · *Priority:* MVP-must · *Verify:* automated e2e
*Moved 2026-12-16 (`00` §32, bead adc-eye.8): formerly AC-NEUT-01. It checks the GitOps history,
not runtime neutrality; NFR-010 is no longer traced.*
*Revised 2026-12-11 r7 (inputs §19.5, A-28: the console commits the runtime manifests generated for
the console objects; FR-136).*
- **Given** the GitOps repo after the full suite
- **When** every manifest in every commit is parsed
- **Then** apart from the generated README/placeholder files, every manifest outside `generated/`
  is a `v1` ConfigMap carrying the console kind annotation and managed label (AC-GITOPS-10); every
  manifest under `generated/` is a runtime object generated for a console object (owner labels of
  `06` §1.3) and was added, changed or removed in the same commit as that console object's
  change; no manifest anywhere is a `Secret` or contains a secret value (AC-CRED-13).

#### AC-GITOPS-16 Runtime objects are derived, not authored
*Trace:* FR-136 · *Priority:* MVP-should · *Verify:* automated e2e
*Moved 2026-12-16 (`00` §32, bead adc-eye.8): formerly AC-NEUT-04. It checks that ArgoCD restores
the runtime objects from git, not runtime neutrality; NFR-011 is no longer traced.*
*Revised 2026-12-11 r7 (runtime objects are restored from their generated manifests in git by
ArgoCD; no console status, A-28).*
- **Given** `at-beta-stub-a` is Ready
- **When** the harness deletes its runtime agent object directly in the cluster
- **Then** it is recreated from the generated manifests in the GitOps repo without any new commit.

#### AC-GITOPS-17 Storage is behind a modular Storage Backend
*Trace:* FR-137, NFR-011, ADR-001, inputs §13.11 · *Priority:* MVP-should · *Verify:* inspection
*Moved 2026-12-16 (`00` §32, bead adc-eye.8): formerly AC-NEUT-06. It checks the Storage Backend,
not runtime neutrality.*
- **Given** the documented Storage Backend interface and the release's configuration
- **When** they are reviewed
- **Then** all persistence of console objects goes through that interface; the ConfigMap
  implementation is selected by configuration; the console API schema and UI contain no
  ConfigMap-specific fields, so a CRD or kro/Crossplane backend could replace it without API/UI
  changes.

### 5.13 Deletion (AC-DEL)

#### AC-DEL-01 Delete a Worker
*Trace:* UC-13, FR-037, FR-074, FR-076, UI-15, UI-40 · *Priority:* MVP-must · *Verify:* automated e2e
*Rewritten 2026-12-12 round 8 (`00` §20.3: a Worker with relationships cannot be deleted; nothing
is removed in cascade).*
- **Given** `at-hook` with two Runtime Agents subscribed to `ep-hook`, and `at-hook2` (Model
  `stub-a`) also subscribed to `ep-hook`
- **When** `bob` opens `at-hook`; then removes its Prompt `p-base`, Models `stub-a`, `stub-b` and
  the `ep-hook` subscription and saves; then clicks Delete on `at-hook` and confirms
- **Then** first, Delete is disabled and the page lists `p-base`, `stub-a`, `stub-b` and `ep-hook`
  as relationships to remove (UI-40); the save is one commit, and after sync both Runtime Agents
  and their inbound routes are gone from the cluster, their Endpoint URLs return 404 at the
  Inbound Auth Proxy, and `at-hook2-stub-a` still accepts webhook deliveries at its own Endpoint
  URL; Delete is then enabled, the confirmation lists nothing else to be removed, and exactly one
  commit removes only the Worker's manifest; `ep-hook`, `p-base` and the Models are unchanged.
  *(r7 expectation, superseded: the confirmation listed the Runtime Agents and the subscription,
  and deleting the Worker removed them.)*

#### AC-DEL-02 Delete a Worker with in-flight agent tasks (withdrawn)
Withdrawn (2026-12-11 r7: not requested — in-flight-task warning; in-flight behaviour is a spike, UC-13 2a) *(2026-12-14 G1: SP-17 reported, `06` V-11; `09` A-66.)*

#### AC-DEL-03 Objects in use cannot be deleted
*Trace:* FR-037, FR-183, FR-200, UI-15, UI-40 · *Priority:* MVP-must · *Verify:* automated e2e
*Reinstated 2026-12-11 r7 third set (inputs §19.6 Q-46).* *Revised 2026-12-12 round 8 (inputs
§20.3, §20.21): also objects that hold a relationship; admins and users alike.*
- **Given** Prompt `p-style`, Model `stub-a`, Connection `echo-a-items`, Credential `echo-a-token`
  (bound in `echo-a-items`) and Endpoint `ep-bearer` (subscribed by `at-beta`), each referenced by
  at least one other object; Worker `at-beta`, referenced by nothing but holding Prompt, Model,
  Connection and Endpoint references; and a user-editable copy of `at-beta`
- **When** `alice` deletes each of them through the API and opens each in the UI; `bob` does the
  same with the user-editable copy
- **Then** each delete is rejected with `409` `inUse` whose `referrers` name the objects
  referencing it and whose `contains` name the objects it holds (e.g. `stub-a`: `contains`
  `stub-inference`; `at-beta`: `referrers` empty, `contains` `p-base`, `stub-a`, `echo-a-items`,
  `ep-open`, `ep-bearer`); `bob` gets the same `409` as `alice`; no commit is made and the
  objects are unchanged; in the UI Delete is disabled for both and the page lists the objects it
  holds and the objects that use it.

#### AC-DEL-04 Unreferenced resources can be deleted (withdrawn)
Withdrawn (2026-12-11 r7: not requested — delete blocking on references, FR-031, A-24)

#### AC-DEL-05 Deleting a Credential deletes its value
*Trace:* FR-045, FR-240, UI-15, Q-8, §5 matrix (Credential delete) · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* FR-045 for a store outside Kubernetes (Vault delete semantics, SP-24, `09` group B; r9) — *answered 2026-12-12 G1 (SP-24)*
*Revised 2026-12-11 r7 (A-24: deleting a Credential deletes its value; delete confirmation, UI-15).*
- **Given** Credential `at-cred` (value typed in the console, AC-CRED-01), not bound anywhere
- **When** `alice` clicks Delete on it, reads the confirmation and confirms
- **Then** the confirmation states that the value is deleted; one commit removes the Credential;
  the secret/ESO entry and the Kubernetes Secret the console created for it no longer exist.
  *(Revised 2026-12-12 r9, `00` §21.2, FR-240:)* the same commit removes `at-cred`'s
  `PushSecret`; after the sync ESO deletes `at-cred`'s Vault path (`deletionPolicy: Delete`);
  the console makes no request to Vault; other Credentials' Vault paths are unchanged. How the
  harness checks "no longer exists" in Vault (KV v2 soft delete of the latest version or
  removal of all versions) is fixed by spike SP-24. *(2026-12-12 G1, SP-24:)* ESO removes the
  whole path (all versions and its metadata), so the harness checks that the path's metadata
  no longer exists.

### 5.14 Connection templates (AC-CAT) — withdrawn

Withdrawn as a whole (2026-12-10 r2): there is no catalog of Connection templates — only the
Connection object (inputs §14.2; FR-120, FR-121, UI-13 and NFR-060 withdrawn). The initial
Connections to-do list (spec §4.11) is not acceptance scope (§1); the behaviour those Connections
rely on is covered by AC-EGRESS and AC-GITREPO.

#### AC-CAT-01 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-02 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-03 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-04 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-05 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-06 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-07 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-08 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-09 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-10 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-11 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-12 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-13 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-14 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

### 5.15 Observability (AC-OBS)

#### AC-OBS-01 One agent call, one correlated trace across Inbound Auth Proxy → agentgateway → Runtime Agent
*Trace:* FR-150, FR-151, NFR-020, G-6 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (metric clause removed, FR-153; UC-15 withdrawn).* *Revised 2026-12-14
(owner decision, `00` §24.1; `09` A-72 withdrawn):* the console's acceptance covers the telemetry
the console and its own components (console, Inbound Auth Proxy) emit, plus what the runtime
emits by default; one trace across the agent's egress call is not required (SP-11: a tool's
egress call is its own trace — runtime configuration, not console scope). The egress clauses
(agentgateway egress span, `echo-origin`'s `traceparent`) are removed.
- **Given** `at-beta` (Model `stub-a`, subscribed to `ep-bearer`)
- **When** `a2a-caller` makes an agent call through `ep-bearer`, sending `traceparent` with trace
  id `T`
- **Then** Tempo returns trace `T` containing spans from the Inbound Auth Proxy and agentgateway
  (inbound route), and the spans the Runtime Agent emits by default for the call (SP-11: kagent
  controller, runtime, model call to `stub-llm`); Loki returns log lines with trace id `T` from
  the proxy, and the Runtime Agent's and agentgateway's log lines for the call as they emit them
  by default.

#### AC-OBS-02 Webhook delivery correlation
*Trace:* FR-151, UC-10 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-ENDPOINT-10
- **When** the delivery's trace ID is looked up
- **Then** the trace starts at the Inbound Auth Proxy's span for `ep-hook` and continues through
  agentgateway into the Runtime Agent and model call; Loki has the proxy's log line with the same
  trace id and identity `endpoint:ep-hook`.

#### AC-OBS-03 Denied egress in telemetry (withdrawn)
Withdrawn (2026-12-11 r7: not requested — prescribed deny telemetry, FR-152, FR-153)

#### AC-OBS-04 Structured log fields (withdrawn)
Withdrawn (2026-12-11 r7: not requested — prescribed log field set, FR-152)

#### AC-OBS-05 Minimum metric set (withdrawn)
Withdrawn (2026-12-11 r7: not requested — prescribed metric set, FR-153)

#### AC-OBS-06 Telemetry links in the UI (withdrawn)
Withdrawn (2026-12-11 r7: not requested — telemetry links, FR-154, UI-11, A-26)

#### AC-OBS-07 Telemetry UI not configured (withdrawn)
Withdrawn (2026-12-11 r7: not requested — telemetry query snippets, UC-15, A-26)

#### AC-OBS-08 Content capture defaults (withdrawn)
Withdrawn (2026-12-11 r7: not requested — content-capture limits, A-26)

#### AC-OBS-09 Every API request is traced
*Trace:* NFR-020, FR-150 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` lists Workers, gets a Prompt and saves a Worker
- **When** Tempo and Loki are queried by the trace IDs returned in response headers
- **Then** each request has a trace and correlated log lines.

### 5.16 Audit (AC-AUDIT)

There is no separate audit log (FR-160, A-29): changes are attributed through the GitOps commit
history (AC-GITOPS-01); agent calls are attributed by the Inbound Auth Proxy (AC-AUDIT-09).

#### AC-AUDIT-01 Mutations are audited (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-161, FR-162, A-29)

#### AC-AUDIT-02 Flag changes are audited (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, A-29)

#### AC-AUDIT-03 Credential reveals, writes and rotations are audited without values (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, A-29)

#### AC-AUDIT-04 Invocations are audited
Withdrawn (2026-12-10: agent calls and webhooks are not console actions; FR-160 revised. Replaced
by AC-AUDIT-09.)

#### AC-AUDIT-05 Denials are audited (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, A-29)

#### AC-AUDIT-06 Logins are audited (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, A-29)

#### AC-AUDIT-07 Commits and audit agree (withdrawn)
Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-162, A-29)

#### AC-AUDIT-08 Audit retention (withdrawn)
Withdrawn (2026-12-11 r7: not requested — audit retention, NFR-051, A-29)

#### AC-AUDIT-09 Agent calls are attributed by the Inbound Auth Proxy to the Endpoint
*Trace:* NFR-050, FR-192, UC-10 (postcondition), UC-22 (postcondition), UC-23 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (no audit stream, A-29).*
- **Given** the agent calls of AC-INVOKE-15…17 and AC-ENDPOINT-13, and the webhook deliveries of
  AC-ENDPOINT-10/11
- **When** Loki and Tempo are queried for the proxy's telemetry
- **Then** each accepted or rejected call has a proxy log entry or span with identity
  `endpoint:<endpoint-name>`; the console recorded nothing for them (no commit).

### 5.17 Runtime neutrality (AC-NEUT)

*Revised 2026-12-16 (`00` §32: kagent is the only runtime; bead adc-eye.8): AC-NEUT-01, -04 and
-06 moved to the GitOps section as AC-GITOPS-15, -16 and -17; AC-NEUT-05 withdrawn. AC-NEUT-02 and
-03 restated 2026-12-16 (`00` §34 item 1, the owner's answer to bead adc-dqr.6 question 1): the
console hides kagent; its API and UI expose the console's own objects, not kagent objects, and
adopt kagent's terms session and task.*

#### AC-NEUT-01 The GitOps repo contains console ConfigMaps and their generated runtime manifests (moved)
Moved to AC-GITOPS-15 (2026-12-16, `00` §32: not a runtime-neutrality check).

#### AC-NEUT-02 The console API does not expose kagent objects
*Trace:* NFR-010, G-7, FR-185, FR-056, inputs §34 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
*Revised 2026-12-11 r7 (provider-specific field names are Helm-defined data, NFR-010).*
*Restated 2026-12-16 (`00` §34 item 1): the console hides kagent's objects; kagent's terms session
and task are adopted and allowed in the API. The API no longer reports the harness (E38 and the
harness name of E2 withdrawn, adc-dqr.6.2), so the harness image reference is no longer listed as
allowed data.*
*Settled 2026-12-17 (release 0.2 check, bead adc-eye.5.2):* the open point of the 0.2 check
(E38 kept `harness`/`harnessImage` and E2 `Config.harness`, which this criterion forbids) is
settled by their removal in adc-dqr.6.2 (PR #257), not by narrowing this criterion: no name in
`api/openapi.yaml`, `pkg/api/openapi.gen.go` or `web/src/api/schema.gen.ts` contains `harness`
(case-insensitive grep, 0 matches).
*Revised 2026-12-17 (owner, review of adc-eye.5.2 item 2):* `a2a` and `contextId` removed from the
list below. They were listed in the runtime-neutral era (2026-12-09) as runtime-specific; A2A 1.0
is the console's public caller protocol (`00` "A2A 1.0 everywhere", FR-189), not a kagent object,
so A2A names (e.g. the enum value `a2a` of `WorkerEndpoints.protocol`, E37) are allowed.
- **Given** the console's published OpenAPI document and all API responses captured during the
  suite
- **When** field names and enum values are scanned
- **Then** no schema field name or schema enum value contains runtime- or proxy-specific names
  (e.g., `kagent`, `agentgateway`, `ModelConfig`, `EgressPolicy`, `AgentTemplate`, `Harness`,
  `HTTPRoute`, `AgentgatewayPolicy`, `AgentgatewayBackend`); runtime-originated
  text is allowed only inside free-text status messages and in **data** configured by the operator
  in the Helm values (preset MCP tool/Skill names, and the names and
  allowed values of the provider-specific Model fields, AC-MODEL-20). The words session and
  task (kagent's terms, adopted by the console) and A2A protocol names are allowed.

#### AC-NEUT-03 The UI does not expose kagent objects
*Trace:* NFR-010, inputs §34 · *Priority:* MVP-must · *Verify:* inspection
*Restated 2026-12-16 (`00` §34 item 1).*
- **Given** every UI screen of this document
- **When** labels, navigation and help texts are reviewed
- **Then** only console terms are used: no kagent object (Agent, Harness, AgentTemplate,
  ModelConfig, EgressPolicy, ...) is shown or named; what kagent runs as an Agent is called a
  Worker (and its Runtime Agents); kagent's terms session and task are used as they are.

#### AC-NEUT-04 Runtime objects are derived, not authored (moved)
Moved to AC-GITOPS-16 (2026-12-16, `00` §32: not a runtime-neutrality check).

#### AC-NEUT-05 Runtime selection is configuration (withdrawn)
Withdrawn (2026-12-16, `00` §32: kagent is the only runtime; there is no runtime selector).

#### AC-NEUT-06 Storage is behind a modular Storage Backend (moved)
Moved to AC-GITOPS-17 (2026-12-16, `00` §32: not a runtime-neutrality check).

### 5.18 Non-functional (AC-NFR)

#### AC-NFR-01 Secrets never in logs, telemetry, events or responses
*Trace:* NFR-001, NFR-002, FR-041, FR-155, FR-191, G-4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (value display at any time; Kubernetes Secret references; no gateway tokens).*
- **Given** the full suite has run (including failure injections, value changes, Generate, rejected
  Endpoint calls and error paths)
- **When** the harness canary-scans: all Loki streams for the run window (incl. the Inbound Auth
  Proxy's logs), the collector file export (traces, logs, metrics), Thanos label values,
  Kubernetes Events in all namespaces, stdout of all release pods, every captured API response and
  error body (HAR files), browser storage after each UI test, and all ConfigMaps in the console
  namespace and the runtime namespace
- **Then** the only matches are the explicit value-display responses of AC-PERM-23, AC-CRED-09,
  AC-CRED-12 and AC-CRED-21, the contents of the value field while a user edits it,
  and the credential headers recorded by `echo-origin`/`stub-llm`; everything else is clean (in
  particular no `ep-bearer-token`, `ep-hook-secret` or `ext-creds` value in any log, span or metric
  of the call path, and no caller `Authorization` or signature value forwarded beyond the Inbound
  Auth Proxy, AC-ENDPOINT-32).

#### AC-NFR-02 List performance (withdrawn)
Withdrawn (2026-12-11 r7: not requested — performance target, NFR-040, A-20)

#### AC-NFR-03 Save → commit (withdrawn)
Withdrawn (2026-12-11 r7: not requested — performance target, NFR-041, A-20)

#### AC-NFR-04 Commit → Synced (withdrawn)
Withdrawn (2026-12-11 r7: not requested — performance target, NFR-042, A-20)

#### AC-NFR-05 Streaming overhead
Withdrawn (2026-12-10: NFR-043 withdrawn — the console does not stream invocations; the streaming
overhead of the Inbound Auth Proxy path, built by this project, is a proxy design target, Q-30.)

#### AC-NFR-06 Webhook latency (withdrawn)
Withdrawn (2026-12-11 r7: not requested — performance target, NFR-044, A-20)

#### AC-NFR-07 Preview latency (withdrawn)
Withdrawn (2026-12-11 r7: not requested — performance target, NFR-045, A-20)

#### AC-NFR-08 Restart recovers all state
*Trace:* FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures and a full API export
- **When** all console pods are deleted and come back
- **Then** a new API export is identical (objects, flags, associations);
  no commit was produced; logins work again.

#### AC-NFR-09 Restart during a save is atomic
*Trace:* FR-131 · *Priority:* MVP-should · *Verify:* automated e2e (fault injection)
- **Given** a Worker save with three Models in progress
- **When** the console pod handling it is killed mid-request
- **Then** the repo contains either one complete commit for the change or none; retrying succeeds.

#### AC-NFR-10 Runtime Agents and agent calls survive console downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-180 (`returnImmediately`)~~ — *resolved 2026-12-12 G1 (SP-32; `09` group B)*
- **Given** an async agent call (`SendMessage` with `configuration.returnImmediately: true`) to `at-beta-stub-a` with
  `#script:delay 60` was submitted by `a2a-caller`
- **When** the console's UI/API workload is scaled to zero for 90 s, during which `a2a-caller`
  makes a sync agent call to `at-beta-stub-a` with an egress probe, and the workload is restored
- **Then** all Runtime Agents stay `Ready` in the cluster throughout; the sync call and its egress
  succeed while the console is down; the async task's result is retrievable with `GetTask`.

#### AC-NFR-11 Webhooks during console UI/API downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the console's UI/API workload is scaled to zero (Inbound Auth Proxy untouched)
- **When** a valid webhook delivery is sent to `at-hook-stub-a` on `ep-hook`
- **Then** it returns 202 and the run executes.

#### AC-NFR-12 Gateway restart
*Trace:* NFR-003, FR-091 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** working egress for `at-beta`
- **When** the agentgateway pods are restarted
- **Then** after they are Ready, allowed probes succeed and denied probes stay denied (no
  fail-open window: probes issued during the restart are never recorded without credential).

#### AC-NFR-13 Authorization tests cover the matrix (withdrawn)
Withdrawn (2026-12-11 r7: not requested — policy-module test rule, NFR-007)

#### AC-NFR-14 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2; NFR-060 withdrawn.)

### 5.19 General UI (AC-UI)

#### AC-UI-01 Navigation and identity
*Trace:* UI-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and `bob`
- **When** each logs in
- **Then** navigation shows Workers, Prompts, Models, Connections, Endpoints, GitRepositories and
  Credentials — and nothing else (no Activity/Invocations section, no template gallery); the
  header shows identity and role.

#### AC-UI-02 Lists
*Trace:* UI-2 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (columns per UI-2; search, sort, "used by" and last-change columns removed: not requested).*
- **Given** fixtures of all kinds
- **When** `bob` and `alice` open each list
- **Then** each row shows name, description and flags (status withdrawn 2026-12-11 r7, A-28); "New" appears only where the role
  may create the kind.

#### AC-UI-03 Error presentation
*Trace:* UI-14, FR-023, FR-034 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (the `409` clause is replaced by the git merge-conflict error, A-31).*
- **Given** a 403 (AC-PERM-08) and a failed save on a merge conflict (AC-WORKER-12)
- **When** they occur in the UI
- **Then** the 403 is shown as a readable message naming the flag and resource; the merge-conflict
  error names the conflict detected, the commit of the change and the commit it attempted to merge
  into.

#### AC-UI-04 Accessibility (withdrawn)
Withdrawn (2026-12-11 r7: not requested — accessibility targets, UI-16)

#### AC-UI-05 Warnings for wide-impact edits (withdrawn)
Withdrawn (2026-12-11 r7: not requested — wide-impact edit warnings, UI-8)

#### AC-UI-06 Common object fields and unique names
*Trace:* FR-033, FR-030, UC-2 (2a), UC-3 (2a), UC-6 (3a), UC-19 (1a) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (labels, created-by and description length removed: not requested; A-22: duplicate names are rejected for every kind).*
- **Given** `bob` creates Prompt `at-common` with a description and Prompt `at-common2` without
  one; `alice` has one fixture of each of the seven kinds
- **When** they are fetched; and `alice` creates, for each kind, an object with the name of the
  existing fixture of that kind
- **Then** each object shows name, description (optional) and flags; every duplicate
  create is rejected with an error naming the duplicate name and no commit.

#### AC-UI-07 Form field rules
*Trace:* UI-50, UI-51, UI-52, UI-53, FR-030, FR-050, FR-170 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-12 r8 (inputs §20.4, §20.13, §20.14, §20.15).*
- **Given** `alice` and `bob`, the shipped defaults and the external base URL unset (variant X)
- **When** `alice` creates, through the UI, a Model with API endpoint typed as
  `api.anthropic.com` and a `webhook` Endpoint whose name is typed as `AT_Ep Hook` and whose
  external-system configuration URL is pasted as `https://github.com/acme/widgets/settings/hooks`;
  and `bob` opens a Model, a Prompt and the Endpoint
- **Then** every URL field (Connection origin, GitRepository remote URL, Model API endpoint,
  Endpoint configuration URL) shows a fixed `https://` label and the stored values are
  `https://api.anthropic.com` and `https://github.com/acme/widgets/settings/hooks`; the name
  field shows the name rule, has auto-capitalisation and autocorrect off and holds `atephook`
  after typing; required fields are marked `*` and each such form shows "* required"; for `bob`
  the permission checkboxes, and for both the unconfigured `External` checkbox, are disabled
  with their label text greyed out.

#### AC-UI-08 Dark mode
*Trace:* UI-54 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-12 r8 (inputs §20.20).*
- **Given** a browser whose colour-scheme preference is dark and that has not used the console
- **When** `bob` opens the console, signs in, switches "Dark mode" off, reloads and navigates to
  another section; then a second browser with a light preference opens it
- **Then** a "Dark mode" switch is at the top of every console screen, including any console
  screen shown before sign-in; the first browser starts dark,
  is light after the switch and stays light after reload and navigation; the second browser
  starts light; the choice is not sent to the console server.

### 5.20 Endpoints and inbound calls (AC-ENDPOINT)

(inputs §14.1, §14.4, §15.1–§15.3, §16.3, §17, §18.3–§18.9, §19.3).
Endpoints are configured in the console; every call to an Endpoint URL, internal or external, is
authenticated per type by the Inbound Auth Proxy (authentication only), processed by agentgateway
(full path and query string) and rewritten into a kagent A2A 1.0 `POST` for exactly one Runtime
Agent served by the kagent controller (FR-088; the console UI/API is not on the request path,
FR-182). Endpoint credentials are selected (a Credential or a Kubernetes Secret name + key,
FR-048), never created, in the Endpoint form (FR-047). Status
codes and their check order are those of §2.4 (FR-179). Examples follow the spec: base
`https://api.example.com`, Endpoint `github`, Worker `review`, Models `alpha` and `beta` →
`https://api.example.com/github/review-alpha` and `…/github/review-beta` (AC-INVOKE-14).

#### AC-ENDPOINT-01 Admin creates an `open` Endpoint
*Trace:* UC-19, FR-170, FR-172, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` opens Endpoints → New
- **When** she enters name `at-ep-open`, a description, selects type `open`, sets `internal`, and
  saves
- **Then** the form shows no Credential field for `open` and states the served modes async, sync
  and sync-streaming; one commit adds the Endpoint with type `open`, no Credential reference and
  flags `internal` set / `external` unset; after sync its ingress/DNS exist per
  AC-ENDPOINT-06; it is visible to `bob` in the Endpoints list and picker.

#### AC-ENDPOINT-02 Admin creates a `webhook` Endpoint selecting an existing credential
*Trace:* UC-19, FR-043, FR-047, FR-048, FR-170, FR-172, FR-173, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (signature settings removed, signature format is Q-50; credential per FR-048).*
*Revised 2026-12-12 r8 (inputs §20.18: preamble helper text, FR-226).*
- **Given** unreferenced Credential `at-gh-secret` (value filled with Generate on the Credential
  form, AC-CRED-21), created beforehand; `alice` opens Endpoints → New
- **When** she creates `at-ep-gh` of type `webhook` selecting `at-gh-secret` and entering an
  external-system configuration URL
- **Then** the form states the served mode "async only, input only" and offers no "Generate"
  control; the preamble field shows the helper text "Text placed before the webhook payload in
  the message the agent receives."; the save makes one commit that references the selected Credential and creates no new
  Credential; after sync `hook-sender` deliveries signed with `at-gh-secret`'s value are accepted
  (`202`) on a subscribed Worker's Endpoint URL (AC-ENDPOINT-10); the external-system
  configuration URL is stored and shown.

#### AC-ENDPOINT-03 Admin creates a `bearer-token` Endpoint selecting an existing token Credential
*Trace:* UC-19, FR-043, FR-047, FR-170, FR-172, FR-173, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** unreferenced Credentials `at-gen-tok` (type `bearer-token`, value generated on the
  Credential form, AC-CRED-21) and `at-tok2` (type `bearer-token`, value entered by the harness),
  created beforehand as Credentials; `alice` opens Endpoints → New
- **When** she creates (a) `at-ep-tok` of type `bearer-token` selecting `at-gen-tok`, and (b)
  `at-ep-tok2` selecting `at-tok2`
- **Then** the form states the served modes async, sync and sync-streaming and offers no
  "Generate" control; each save makes one commit referencing the selected Credential and creates no
  new Credential; after sync a call with `Authorization: Bearer <value>` to a subscribed Worker's
  Endpoint URL is served (AC-ENDPOINT-12).

#### AC-ENDPOINT-04 Endpoint field validation
*Trace:* UC-19 (1a, 1b, 1c), FR-030, FR-171, FR-173, FR-035, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (name length, Credential-type matching and immutable name removed: not requested). Revised r7 third set (sharing a credential between Endpoints is not rejected, inputs §19.6 Q-54).*
- **Given** `alice`
- **When** she submits Endpoints with: names `GitHub`, `git_hub`, `-gh`, an existing name; each
  reserved name `healthz`, `livez`, `readyz`, `metrics`; type `webhook` or `bearer-token` without a
  credential; type `open` with a credential; an unknown type; a non-existent Credential
- **Then** each is rejected with a field-specific error; nothing is committed. An Endpoint
  referring to a Credential already used by another Endpoint is saved.

#### AC-ENDPOINT-05 Endpoint kind permissions
*Trace:* FR-011, FR-012, FR-014, FR-010, FR-145, UC-12 (d), UC-20, §5 matrix (Endpoint create, read, update, enable / disable, delete, change flags), Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the shipped per-kind defaults; `ep-bearer` (adminEdit set, shipped default), `ep-user`
  (adminEdit cleared by `alice`) and an unreferenced disposable Endpoint of each flag state
- **When** `bob` lists and gets all Endpoints, sends an Endpoint create, updates the description,
  clears and sets `internal`, and deletes the disposable copies of each; `alice` does the same on
  the adminEdit-set ones
- **Then** `bob` can read every Endpoint incl. subscribers and URLs; his create returns 403
  `adminOnlyKind`; on `ep-user` his update, disable/enable and delete succeed with commits naming
  `sub-bob`; on adminEdit-set Endpoints each returns 403 `adminEdit` with no commit and the form is
  read-only; `alice` succeeds everywhere. (With changed defaults: AC-PERM-32.)

#### AC-ENDPOINT-06 `internal` / `external` flags configure ingress routes and side DNS per the Helm values
*Trace:* FR-174, FR-176, FR-141, UC-19 (step 5), UC-20 (step 3, 1a), UI-22, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the fixture ingress/DNS configuration (§2.4) and `at-beta` subscribed to
  `at-ep-flags` (type `open`, created by `alice` with `internal` only); in a second phase, an
  install in which `at-ep-flags` is the only Endpoint with `external` set
- **When** `alice` (1) sets `external`, (2) clears `internal`, (3) sets `internal` again, waiting
  for sync after each save; then in the second phase clears `external` on `at-ep-flags`; and
  separately the harness makes the external DNS provider reject writes and `alice` toggles
  `external` on another Endpoint
- **Then** after each step exactly one ingress route exists for that Endpoint per enabled side,
  using the side's configured ingress class, and none for a cleared side; `stub-dns` holds the
  side's `DNS_RECORD` while at least one Endpoint has a route on that side and holds no
  Endpoint-specific record; in the second phase the external `DNS_RECORD` is removed with the last
  external route; an agent call to `at-beta-stub-a`'s URL succeeds on each enabled side and is not served
  on a cleared side (`404` or no route); with the DNS provider failing, the record is not
  published (`stub-dns`). *(Ingress/DNS status on the Endpoint detail and the `Error` status:
  Withdrawn (2026-12-11 r7: A-28).)*

#### AC-ENDPOINT-07 Neither flag disables the Endpoint without deleting it
*Trace:* FR-174, FR-179, FR-176, UC-20, UC-21 (2c), UC-18 (1c), Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` and `at-alpha` subscribed to `at-ep-dis` (type `bearer-token`, both flags
  set) and serving calls
- **When** `alice` clears both flags and saves; then `bob` subscribes `at-nosub` to it; then
  `alice` sets `internal` again
- **Then** while both flags are cleared the Endpoint is shown as "disabled" (list, detail, Worker
  pages, no URLs), the Endpoint object, its Credential and all subscriptions still exist (API and
  git), its ingress routes are removed (the side DNS
  records stay while other Endpoints keep routes on that side), and every call to its former URLs
  (valid token) returns `404` byte-identical to an unknown Endpoint with **no run**; subscribing
  `at-nosub` is allowed and the UI notes the Endpoint is disabled; after re-enabling, routes and
  URLs are restored for all three Workers on the internal side without editing them, and calls
  with the unchanged token are served once the proxy has reloaded (FR-181).

#### AC-ENDPOINT-08 A Worker must subscribe to be callable; unknown targets → 404
*Trace:* FR-178, FR-179, FR-177, UC-21, UC-10 (3a, 3d), UC-22 (2a, 2d), UC-23 (1a), inputs §15.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `ep-bearer` (subscribed by `at-beta`, not by `at-nosub`) and `ep-hook`, `ep-open`
- **When** with valid credentials for each Endpoint the harness calls: (a)
  `<base>/ep-bearer/at-nosub-stub-a` (Worker exists and is Ready, not subscribed); (b)
  `<base>/ep-bearer/at-nothere-stub-a` (unknown Runtime Agent); (c)
  `<base>/ep-unknown/at-beta-stub-a` (unknown Endpoint); (d) `<base>/ep-open/at-nosub-stub-a`; (e) a
  validly signed webhook delivery to `<base>/ep-hook/at-beta-stub-a`; then `bob` subscribes
  `at-nosub` to `ep-bearer` and (a) is repeated after the proxy has reloaded; then he unsubscribes it and (a)
  is repeated again
- **Then** (a)–(e) return `404` with byte-identical bodies (apart from request ids) and no run;
  after subscribing, (a) is served by `at-nosub-stub-a`; after unsubscribing, (a) returns `404`
  again.

#### AC-ENDPOINT-09 One request, one Runtime Agent (no fan-out)
*Trace:* FR-178, FR-175, FR-071, UC-21 (postcondition), inputs §15.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` (Runtime Agents `at-hook-stub-a`, `at-hook-stub-b`) and Worker `at-hook2`
  (Model `stub-a`) both subscribed to `ep-hook`; `at-alpha` and `at-beta` both subscribed to
  `ep-bearer`
- **When** `hook-sender` sends one valid delivery with a unique marker to the Endpoint URL of
  `at-hook-stub-b`; `a2a-caller` makes one sync call to `at-alpha-stub-a` on `ep-bearer`; and
  valid requests are sent to `<base>/ep-hook` and `<base>/ep-bearer` (no Runtime Agent segment)
- **Then** `stub-llm` records exactly one request carrying the marker, from
  `at-hook-stub-b`, and none from `at-hook-stub-a` or `at-hook2-stub-a`; exactly one request for
  the sync call, from `at-alpha-stub-a`, and none from `at-alpha-stub-b` or `at-beta-stub-a`; the
  two requests without a Runtime Agent segment return `404` and cause no run.

#### AC-ENDPOINT-10 Webhook: a valid Standard Webhooks signature starts an async run (input only)
*Trace:* UC-10, FR-172, FR-180, FR-186, FR-192, FR-151 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088, FR-180~~ — *resolved 2026-12-12 G1 (SP-35, SP-32; `09` group B)*
*Revised 2026-12-11 r7 (no timing figure, no delivery-ID fallback, no metric; whether kagent returns the task immediately is a spike, A-40).*
- **Given** `at-hook` subscribed to `ep-hook`; `hook-sender` holds `ep-hook-secret`; the stub
  script is `#script:delay 30` followed by `#script:echo-input`
- **When** `hook-sender` sends a valid signed payload with a unique marker to the internal Endpoint
  URL of `at-hook-stub-a`, and once more to its external Endpoint URL
- **Then** each returns `202` (from agentgateway) with no result content; `stub-llm` receives a
  request from `at-hook-stub-a` whose input message contains the payload with its marker, and the
  run completes afterwards (the trace shows the Runtime Agent span ending successfully); the
  proxy's log entry and trace carry identity `endpoint:ep-hook`; the console records nothing about
  the delivery (no commit).

#### AC-ENDPOINT-11 Webhook: missing, wrong or tampered signature → 401, no run
*Trace:* UC-10 (3c), FR-172, FR-179 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` subscribed to `ep-hook`
- **When** `hook-sender` sends to `at-hook-stub-a`'s Endpoint URL a payload (a) without the
  `webhook-signature` header (§2.4), (b) signed with a wrong secret, (c) whose body was modified after signing, (d) signed
  with the secret of `at-ep-gh` (another webhook Endpoint), and (e) with a valid
  `Authorization: Bearer <ep-bearer-token>` instead of a signature
- **Then** each returns `401` with no run; each failure is logged by the Inbound Auth
  Proxy without the secret or signature value.

#### AC-ENDPOINT-12 Bearer-token: missing or wrong token → 401, no run
*Trace:* UC-22 (2c), FR-172, FR-179 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` calls `at-beta-stub-a`'s internal and external Endpoint URLs on
  `ep-bearer` (a) without `Authorization`, (b) with a wrong token, (c) with the token of
  `ep-bearer-2`, (d) with the correct token in a query parameter or another header instead of
  `Authorization: Bearer`, (e) with the correct token as a different scheme (`Basic`), and (f)
  with the correct token
- **Then** (a)–(e) return `401` with no run and are logged by the proxy; (f) is
  served (sync answer).

#### AC-ENDPOINT-13 Open: no authentication required
*Trace:* UC-23, FR-172, FR-180, FR-186, FR-189, FR-192 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-180 (`returnImmediately`), Q-41~~ — *resolved 2026-12-12 G1 (SP-32; `09` group B)*
- **Given** `at-beta` subscribed to `ep-open`
- **When** `a2a-caller` sends, without any credential and with `A2A-Version: 1.0`, a `SendMessage`
  without `configuration.returnImmediately` (`#script:answer OPEN-OK`), a `SendMessage` with
  `configuration.returnImmediately: true` followed by `GetTask` on the same bare URL, and a
  `SendStreamingMessage` (`#script:stream 5 300`) to `at-beta-stub-a`'s Endpoint URL on
  `ep-open`; and one sync call carrying an arbitrary `Authorization` header
- **Then** all are served: the sync call returns `OPEN-OK`, the async call returns an A2A Task and
  later the result, the stream delivers incremental events; the call with an arbitrary header is
  served the same way; the proxy logs identity `endpoint:ep-open` with no caller identity.

#### AC-ENDPOINT-14 Invocation modes per Endpoint type
*Trace:* FR-186, FR-180, FR-172, FR-189, UC-22 (step 1, 3), UC-23 (step 3), Q-41, inputs §15.2, inputs §17 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~Q-41 (request form honoured by kagent), FR-180~~ — *resolved 2026-12-12 G1 (SP-32; `09` group B)*
*Revised 2026-12-11 r7 (A-41: every `webhook` body is encapsulated as an async call; `400 modeNotAllowedForEndpointType` withdrawn, inputs §19.6 Q-55).*
- **Given** `at-beta` subscribed to `ep-open` and `ep-bearer`, and `at-hook` subscribed to
  `ep-hook`
- **When** for `ep-open` and `ep-bearer` each mode is requested through the A2A 1.0 request form
  (§2.4) with valid authentication: `SendMessage` (sync), `SendMessage` with
  `configuration.returnImmediately: true` (async) and `SendStreamingMessage` (sync-streaming); for
  `ep-hook` `hook-sender` sends mode `valid` (plain POST)
- **Then** `ep-open` and `ep-bearer` serve all three modes as requested (complete answer / A2A Task
  then result via `GetTask` / SSE stream); `ep-hook` serves the plain POST as async (`202`, input
  only; A2A bodies on `webhook` Endpoints: AC-ENDPOINT-36).

#### AC-ENDPOINT-15 Path remainder and query string reach agentgateway verbatim; kagent receives a plain A2A 1.0 request
*Trace:* FR-187, FR-088, FR-175, FR-189, UC-10 (step 3, 4), UC-18 (step 1), UC-22 (step 2), UC-23 (step 2), inputs §15.3, inputs §18.3 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088 (agentgateway rewrite)~~ — *resolved 2026-12-12 G1 (SP-36); the kagent receipt is still confirmed by SP-31 (V-24, `09` group B)* — *confirmed 2026-12-14 G2 (SP-31): kagent receives `POST /agents/<runtime-ns>/<a>`, no rest, no query*
*Revised 2026-12-11 r7 (agent-card request removed, A-39; trailing slash asserted as verbatim, FR-187).*
- **Given** install variant R (`agent-recorder` as agentgateway's A2A backend, §3.3) and the
  standard install; Worker `review` (Models `alpha`, `beta`) subscribed to `ep-open` and
  `ep-bearer`
- **When** `a2a-caller` sends, byte for byte, each with an A2A 1.0 `SendMessage` body and
  `A2A-Version: 1.0`: (a) `POST <base>/ep-open/review-alpha/x/y?a=1`; (b)
  `POST <base>/ep-bearer/review-alpha/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1` with the token;
  (c) `POST <base>/ep-open/review-beta/deep/path/`; (d) `POST <base>/ep-open/review-beta/` (trailing
  slash only); (e) `POST <base>/ep-open/review-alpha` (bare URL, no query); and `hook-sender` sends
  (g) a valid delivery to `<base>/ep-hook/at-hook-stub-a/extra?src=gh`
- **Then** agentgateway's inbound access log records for (a) remainder `/x/y` and query `a=1`, for
  (b) the raw remainder `/a%2Fb/%7Euser/x;y` and raw query `q=a%20b&q=c&empty=&Z=1`, for (c)
  `/deep/path/`, for (d) `/`, for (g) `/extra` and `src=gh` — each after
  `/<endpoint-name>/<runtime-agent-id>` and not decoded, re-encoded, reordered, de-duplicated,
  filtered or stripped; in variant R `agent-recorder` records for (a)–(e) and (g) exactly one
  `POST /agents/<runtime-ns>/<runtime-agent-id>` with empty query, no Endpoint name, no remainder,
  header `A2A-Version: 1.0` and a valid A2A 1.0 JSON-RPC `SendMessage` body (for (g) an async
  `SendMessage` with the payload in the input message), each under the addressed Runtime Agent only
  (`review-alpha` for (a), (b), (e); `review-beta` for (c), (d); `at-hook-stub-a` for (g)). In the
  standard install (a)–(e) are answered by the addressed Runtime Agent like a bare-URL call and (g)
  returns `202`; the Inbound Auth Proxy's access log shows the same raw remainder and query as
  agentgateway's (secondary evidence).

#### AC-ENDPOINT-16 One Endpoint per token or shared secret
*Trace:* FR-173, FR-177, UC-19 (1c), Q-36, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` must accept two bearer tokens: it subscribes to `ep-bearer` and
  `ep-bearer-2`
- **When** `a2a-caller` calls `at-beta-stub-a` on `ep-bearer` with `ep-bearer-token` and with
  `ep-bearer-2-token`, and on `ep-bearer-2` with each token; `alice` sends an Endpoint update that
  adds a second Credential to `ep-bearer`; and `alice` creates `at-ep-dup` referring to
  `ep-bearer-token`
- **Then** each token is accepted only on its own Endpoint (the other combination returns `401`);
  the Endpoint schema holds exactly one Credential reference and the update is rejected (400, no
  commit); the duplicate reference is rejected with a validation error.

#### AC-ENDPOINT-17 Unknown Endpoint → 404, failed authentication on a known Endpoint → 401 (accepted)
*Trace:* FR-179, UC-10 (3a, 3c, 3d), UC-22 (2a, 2c, 2d), Q-25, inputs §13.10 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `ep-bearer` (known, subscribed by `at-beta`), `ep-hook` (known, subscribed by
  `at-hook`), an unused name `ep-none`, and `ep-off` (disabled)
- **When** requests with a wrong token / wrong signature are sent to `<base>/ep-bearer/at-beta-stub-a`,
  `<base>/ep-hook/at-hook-stub-a`, `<base>/ep-none/at-beta-stub-a`, `<base>/ep-off/at-alpha-stub-a`
  and `<base>/ep-bearer/at-nosub-stub-a`
- **Then** the two known Endpoints with subscribed Runtime Agents return `401`; the unknown and the
  disabled Endpoint return `404`; the non-subscribed Runtime Agent on a known Endpoint returns
  `ORDER_404_401` (§2.4: `401` — authentication precedes the subscription check); none starts a
  run.

#### AC-ENDPOINT-18 Endpoint form
*Trace:* UI-21, UI-5, FR-170, FR-171, FR-172, FR-174, FR-186, FR-047, FR-048, FR-145, UC-19 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (credential field per FR-048; signature settings removed, Q-50).*
- **Given** `alice` opens Endpoints → New and the edit form of `ep-off`; `bob` opens `ep-bearer`
- **When** `alice` types names, switches the type between `open`, `webhook` and `bearer-token`, and
  toggles `Internal` / `External`
- **Then** the name is validated; the type selector shows the served modes for each type
  (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only, input only); the
  credential field appears only for `webhook` and `bearer-token`, offering a console Credential or
  a Kubernetes Secret name + key, with no "Generate" or "Create" control; for `webhook` the
  optional external-system configuration URL field is shown; `Internal` / `External` are pre-set
  from the configured Endpoint defaults on create (shipped: `Internal` only); a clear "Disabled"
  indicator is shown when neither flag is set (`ep-off`); the `Internal`/`External` checkboxes are
  visually separate from the permission checkboxes next to Save; for `bob` the form is read-only.

#### AC-ENDPOINT-19 Endpoint detail page
*Trace:* UI-22, UI-2, FR-175, FR-176, FR-186, UC-19 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (agent-card text removed, A-39; "used by" count removed: not requested; ingress/DNS status removed, A-28).*
- **Given** `ep-bearer` (subscribed by `at-alpha`, `at-beta`, `at-locked`, `at-rel-src`, `at-real`)
- **When** `bob` opens its detail page
- **Then** the detail shows type `bearer-token`, the served modes, the enabled sides ("DNS not
  managed" for a side without DNS configuration, FR-176), the list of subscribing Workers and, per subscribed Runtime Agent, its internal
  and external Endpoint URLs with copy buttons (same strings as on the Worker pages,
  AC-INVOKE-13); `ep-hook`'s detail page states "input only, async".

#### AC-ENDPOINT-20 Subscribing: the Endpoint's adminConnect governs adding
*Trace:* FR-177, FR-015, FR-019, UC-21 (2b), UI-5, UI-7, §5 matrix (Worker subscribe to an Endpoint, Endpoint connect) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (flags unset) and `ep-locked` (adminConnect set), `ep-open` (unset)
- **When** `bob` opens the Endpoints picker and sends an API update subscribing `at-beta` to
  `ep-locked`; then to `ep-pinned`; `alice` subscribes `at-beta` to `ep-locked`; `alice` later sets
  adminConnect on `ep-open` while `at-beta` is subscribed; then `bob` edits `at-beta`'s description
  and finally removes the `ep-locked` subscription
- **Then** `ep-locked` is greyed out in the picker with the tooltip; `bob`'s subscription returns
  403 `adminConnect` naming `ep-locked`, no commit; `ep-pinned` subscribes successfully; `alice`
  succeeds; the existing `ep-open` subscription stays and keeps serving calls after the flag is set;
  `bob`'s description edit succeeds; his removal of the `ep-locked` subscription succeeds (the
  Endpoint's flags never block removal).

#### AC-ENDPOINT-21 A subscription is governed by its own Admin relate
*Rewritten 2026-12-12 r8 (inputs §20.1, §20.2; superseded: "governed by the Worker's adminRelate").*
*Trace:* FR-177, FR-017, FR-019, UC-21 (2a), UI-6, §5 matrix (Worker subscribe, unsubscribe) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-rel-src` (adminEdit unset; its subscription to `ep-bearer` has Admin relate) and
  `at-locked` (adminEdit set)
- **When** `bob` subscribes `at-rel-src` to `ep-open`, then unsubscribes it from `ep-open` and
  from `ep-bearer`; and subscribes `at-locked` to `ep-open`; `alice` unsubscribes `at-rel-src`
  from `ep-bearer`
- **Then** `bob`'s subscribe and unsubscribe of `ep-open` on `at-rel-src` succeed; his
  unsubscribe from `ep-bearer` returns 403 `adminRelate` and that subscription is shown locked;
  on `at-locked` 403 `adminEdit`; no commit for the denied requests; `alice`'s change succeeds
  with one commit; each accepted change takes effect at the Inbound Auth Proxy without restart
  (FR-181).

#### AC-ENDPOINT-22 The Endpoint's Credential reference is governed by the Endpoint
*Trace:* FR-184, FR-017, FR-015, §5 matrix (Endpoint relate-edit, Credential connect) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `ep-user` (adminEdit unset, credential relationship unlocked, Credential
  `ep-dev-token`), `ep-user-rel` (Admin relate set on its credential relationship, *r8, inputs
  §20.1*) and Credentials `restricted-token` (adminConnect) and an unreferenced
  `at-dev-token-3` (flags unset)
- **When** `bob` changes `ep-user`'s Credential to `restricted-token`, then to `at-dev-token-3`;
  and changes `ep-user-rel`'s Credential
- **Then** the change to `restricted-token` returns 403 `adminConnect`; the change to
  `at-dev-token-3` succeeds and after the proxy has reloaded only the new token is accepted on `ep-user`; the
  change on `ep-user-rel` returns 403 `adminRelate`; no commit for the denied requests.

#### AC-ENDPOINT-23 Deleting an Endpoint keeps its credential
*Trace:* FR-183, FR-037, FR-200, UI-15 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 third set (an Endpoint with subscribers cannot be deleted, AC-DEL-03; inputs §19.6 Q-46).*
*Revised 2026-12-12 round 8 (inputs §20.3): an Endpoint that references a Credential holds a
relationship and cannot be deleted until its credential slot no longer references it.*
- **Given** `at-ep-free` (no subscribers, referring to the existing Credential `at-free-tok`)
- **When** `alice` deletes `at-ep-free`; then changes its credential slot to a Kubernetes Secret
  name + key and deletes it again, confirming the dialog
- **Then** the first delete returns `409` `inUse` with `contains` `at-free-tok` and no commit; the
  second: one commit removes it; after sync its URLs return `404`; `at-free-tok` and its
  secret/ESO entry still exist.

#### AC-ENDPOINT-24 Endpoint configuration reloads without restart
*Trace:* FR-181, UC-14 (step 3), UC-21 (step 3), UC-19 (step 5) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (no timing parameter; Generate on the Credential, FR-043).*
- **Given** the Inbound Auth Proxy pods are recorded (UIDs, restart counts)
- **When** `alice` creates Endpoint `at-ep-new` and `bob` subscribes a new Worker `at-sub3` to it
  and to `ep-hook`; `alice` generates a new value for `ep-hook-secret`; `alice` changes `at-ep-new`
  from `open` to `bearer-token` selecting the existing Credential `at-tok-new`; `alice` clears
  `internal` on `at-ep-new`; finally the harness blocks the secret/ESO refresh, `alice` creates
  Credential `at-tok-late` and Endpoint `at-ep-late` (type `bearer-token`, `internal`) referring to
  it, subscribes `at-sub3`, and the harness later unblocks the refresh
- **Then** each change becomes effective at the proxy (new URLs served, the new secret enforced,
  the token required, the cleared side not served); while the Secret of `at-ep-late` is missing,
  calls to `at-ep-late` return `503` and all other Endpoints serve with the new configuration;
  after the refresh `at-ep-late` is served; pod UIDs and restart counts are unchanged.

#### AC-ENDPOINT-25 Calls are handled by the Inbound Auth Proxy, not the console
*Trace:* FR-182, FR-185, FR-088, NFR-031, inputs §13.6, inputs §14.4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the console's UI/API workload is scaled to zero (Inbound Auth Proxy untouched)
- **When** `hook-sender` sends a valid and a wrongly signed delivery to `at-hook-stub-a` on
  `ep-hook`, `a2a-caller` calls `at-beta-stub-a` on `ep-bearer` and `ep-open`, and separately a
  validly signed delivery is sent to the same path on the console's own URL
- **Then** the proxy answers 202, 401, 200 and 200 respectively and the valid calls run; the
  request to the console URL is not processed as an agent call (404, or no response while scaled
  down; after restore still 404); the console's logs and traces contain none of these requests.

#### AC-ENDPOINT-26 Inbound payload limit 1 MiB → 413 (withdrawn)
Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6)

#### AC-ENDPOINT-27 Runtime Agent unavailable → 503
*Trace:* UC-10 (4a), UC-22 (3a), UC-23 (3a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hook-stub-a` and `at-beta-stub-a` are not Ready (the harness scales them down via
  the runtime)
- **When** a valid webhook delivery and a valid sync call are sent to their Endpoint URLs
- **Then** both return `503`; after recovery the same requests return 202 / 200.

#### AC-ENDPOINT-28 Authentication failures are rate-limited per source; `open` limit optional (withdrawn)
Withdrawn (2026-12-11 r7: not requested — authentication-failure and `open` rate limits, NFR-005, A-21)

#### AC-ENDPOINT-29 Create defaults and the `open` + `external` warning
*Trace:* FR-174, FR-145, UC-19 (2, 2a), UI-21, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the shipped defaults and `alice` opening Endpoints → New
- **When** she leaves the flags untouched; then selects type `open`, ticks `External` and saves
- **Then** `Internal` is pre-ticked and `External` unticked; choosing `open` with `External` shows
  the warning "Anyone on the internet can call subscribed agents" and the save succeeds without a
  confirmation step (one commit).

#### AC-ENDPOINT-30 Webhook Endpoints are input-only: no result through the Endpoint
*Trace:* FR-180, FR-179, FR-186, FR-172, UC-10 (step 5, 3e, postcondition), UI-17, UI-22, inputs §18.4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (A-41: task-operation bodies are encapsulated, not rejected; dedupe removed, A-40; agent-card path removed, A-39).*
- **Given** `at-hook` subscribed to `ep-hook`, and a webhook delivery that returned `202` (stub
  script `#script:answer HOOK-RESULT`)
- **When** `hook-sender` sends to `at-hook-stub-a`'s Endpoint URL on `ep-hook`, validly signed:
  (a) mode `a2a-gettask` and (b) mode `a2a-cancel` for that task; (c) mode `get`; and the harness
  inspects every response body of `ep-hook`
- **Then** (a) and (b) are accepted as new input (`202`, AC-ENDPOINT-36) and return no task state
  or result; (c) returns `405` from agentgateway; no response from `ep-hook` ever contains
  `HOOK-RESULT` or other result content.

#### AC-ENDPOINT-31 Every call, internal and external, takes the path proxy → agentgateway → kagent
*Trace:* FR-088, FR-188, FR-187, FR-172, NFR-003, UC-10 (step 2–4), UC-22 (step 2), UC-23 (step 2), G-6, inputs §18.3 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088 (agentgateway rewrite)~~ — *resolved 2026-12-12 G1 (SP-36); the kagent receipt is still confirmed by SP-31 (V-24, `09` group B)* — *confirmed 2026-12-14 G2 (SP-31): kagent receives `POST /agents/<runtime-ns>/<a>`, no rest, no query*
- **Given** install variant R and the standard install; `at-beta` subscribed to `ep-bearer` and
  `ep-open`; `at-hook` subscribed to `ep-hook`
- **When** `a2a-caller` sends one sync `SendMessage` each through the internal base URL (from a
  test pod inside the platform network, incl. a pod in the runtime namespace) and through the
  external base URL (from outside the cluster) to `at-beta-stub-a` on `ep-bearer` and `ep-open`,
  and `hook-sender` sends one valid delivery each to the internal and external URL of
  `at-hook-stub-a` on `ep-hook`, each with a fresh `traceparent`
- **Then** for every call — internal and external alike — the trace shows, in this order, a span
  of the Inbound Auth Proxy (authentication, with the side), a span of agentgateway (inbound) and
  the Runtime Agent's span; the proxy's log and agentgateway's inbound access log each have exactly
  one entry for the call; in variant R `agent-recorder` records the call as
  `POST /agents/<runtime-ns>/<runtime-agent-id>` (no Endpoint name in the path or body); no call
  reaches the Runtime Agent without both hops (AC-INVOKE-21 for direct attempts).

#### AC-ENDPOINT-32 The Inbound Auth Proxy strips credentials and identity headers on every type
*Trace:* FR-191, FR-172, FR-192, NFR-001, UC-10, UC-22, UC-23 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (A-46 accepted; "include headers" setting removed: not requested).*
- **Given** install variant R; `at-beta` on `ep-open` and `ep-bearer`; `at-hook` on `ep-hook`; stub
  script `#script:echo-input`
- **When** valid calls are sent to each Endpoint carrying `Authorization` (the token on
  `ep-bearer`, an arbitrary value on `ep-open`), `Cookie: s=CANARY-cookie`, the forged identity
  headers of §2.4, and for `ep-hook` the valid signature header
- **Then** `agent-recorder` (variant R) and agentgateway's access log show none of
  `Authorization`, `Cookie`, the signature header or the forged identity headers on any forwarded
  request; the only caller identity forwarded is `endpoint:<endpoint-name>` (AC-ENDPOINT-34); in
  the standard install the input message received by `stub-llm` for the `ep-hook` delivery
  contains none of the stripped headers or their values; a canary scan of runtime logs and traces
  finds neither the token nor the signature nor the cookie value.

#### AC-ENDPOINT-33 Rejection checks run in the decided order
*Trace:* FR-179, UC-10 (3a–3e), UC-22 (2a–2d), UC-23 (1a, 1b), Q-25 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-11 r7 (the `webhook` mode case is removed: A-41, Q-55). Revised r7 third set (oversize cases removed: no payload limit, `00` §19.6).*
- **Given** `ep-bearer` (subscribed by `at-beta`, not by `at-nosub`), `ep-hook` (subscribed by
  `at-hook`), `ep-off` (disabled) and the unknown name `ep-none`
- **When** the harness sends requests that fail several checks at once: (1) `ep-none` and `ep-off`
  with no credentials; (2) withdrawn (oversize body); (3) `ep-bearer` / `at-nosub-stub-a` with a normal body and a wrong token;
  (4) `ep-hook` / `at-nothere-stub-a` with a valid signature; (5) `GET ep-hook/at-hook-stub-a` with
  a valid signature over the empty body; (6) `ep-bearer` / `at-nosub-stub-a` with the valid token
- **Then** the answers are (1) `404`, (3) `401`, (4) `404` — from the Inbound Auth
  Proxy — (5) `405` from agentgateway, and (6) `404` (proxy); the `404` bodies of (1), (4) and (6)
  are byte-identical (apart from request ids); none starts a run.

#### AC-ENDPOINT-34 One caller identity per Endpoint; callers of an Endpoint share it
*Trace:* FR-192, FR-172, FR-173, UC-23 (postcondition), UC-22 (postcondition), UC-10 (postcondition), NFR-050, inputs §18.5 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-180 (`returnImmediately`)~~ — *resolved 2026-12-12 G1 (SP-32; identity per Endpoint: SP-05; `09` group B)*
- **Given** `at-beta` subscribed to `ep-open`, `ep-bearer` and `ep-bearer-2`; two independent
  callers `c1` and `c2` (separate `a2a-caller` instances, different source addresses)
- **When** `c1` starts an async task `T1` on `ep-open` and `c2` calls `GetTask` for `T1` on
  `ep-open`; `c1` starts an async task `T2` on `ep-bearer` with `ep-bearer-token` and `c2` calls
  `GetTask` for `T2` on `ep-bearer` with the same token and on `ep-bearer-2` with
  `ep-bearer-2-token`
- **Then** the proxy logs, traces and the identity received by the runtime carry
  `endpoint:ep-open` for both `c1` and `c2` on `ep-open` and `endpoint:ep-bearer` for both on
  `ep-bearer` (no per-caller identity); `c2` retrieves `T1` and `T2` through the Endpoint they were
  created on (shared identity, accepted); MVP-should clause (runtime task ownership): `c2`'s
  `GetTask` for `T2` through `ep-bearer-2` returns no task and no result, so separate Endpoints
  separate callers.

#### AC-ENDPOINT-35 A2A 1.0 only
*Trace:* FR-189, FR-186, FR-180, UI-17, UI-22, UC-22 (step 1, 3), inputs §18.9 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `at-beta` subscribed to `ep-bearer`; the console UI help texts, the OpenAPI document
  and the user documentation shipped with the release
- **When** `a2a-caller` sends `SendMessage`, `SendStreamingMessage`, `GetTask` and `CancelTask`
  with `A2A-Version: 1.0` to the bare Endpoint URL; sends `SendMessage` with
  `configuration.returnImmediately: true` and a push-notification config whose URL is the
  harness's callback receiver; sends a pre-1.0 method name (`message/send`); and the texts are
  searched for A2A method names
- **Then** the four 1.0 methods are served; the push-notification config is accepted and passed
  to the runtime unchanged (MVP-should clause: the callback arrives at the harness receiver
  directly from the runtime, not through the Inbound Auth Proxy); the pre-1.0 method name gets a
  JSON-RPC error (method not found) and starts no run; every A2A method name in the console texts
  and documents is an A2A 1.0 name (`SendMessage`, `SendStreamingMessage`, `GetTask`,
  `CancelTask`, `configuration.returnImmediately`) — none of `message/send`, `message/stream`,
  `tasks/get`, `tasks/cancel` or "blocking" occurs.
#### AC-ENDPOINT-36 A2A bodies on `webhook` Endpoints are encapsulated, not rejected
*Trace:* FR-180, FR-186, FR-088, UC-10 (step 4), Q-55 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088 (agentgateway rewrite)~~ — *resolved 2026-12-12 G1 (SP-35; `09` group B)*
*New 2026-12-11 r7 (inputs §19.3, A-41).*
- **Given** install variant R and the standard install; `at-hook` subscribed to `ep-hook`; stub
  script `#script:echo-input`
- **When** `hook-sender` sends validly signed deliveries whose bodies are A2A 1.0 requests: mode
  `a2a-sync` (`SendMessage` without `configuration.returnImmediately`), `a2a-stream`
  (`SendStreamingMessage`), `a2a-gettask` (`GetTask`) and `a2a-cancel` (`CancelTask`)
- **Then** none is rejected with `400`; each returns `202` like a plain delivery; in variant R
  `agent-recorder` records for each one new async A2A 1.0 `SendMessage` whose fields are set by
  agentgateway and whose message body carries the received A2A request unchanged; in the standard
  install `stub-llm` receives from `at-hook-stub-a` an input message containing the received A2A
  request; no existing task is read or cancelled.

#### AC-ENDPOINT-37 Webhook: a GitHub-format signature is verified with the same credential
*Trace:* UC-10, FR-172, FR-179, FR-191 · *Priority:* MVP-must · *Verify:* automated e2e · *Pending spike:* ~~FR-088 (the `202` and the run behind agentgateway)~~ — *resolved 2026-12-12 G1 (SP-35; `09` group B)*
*New 2026-12-11 r7 (inputs §19.7 Q-58).*
- **Given** `at-hook` subscribed to `ep-hook`; `hook-sender` holds `ep-hook-secret` (the
  `whsec_…` value produced by **Generate**); stub script `#script:echo-input`
- **When** `hook-sender` sends to `at-hook-stub-a`'s external Endpoint URL (a) mode
  `github-valid` with a unique marker, (b) `github-wrong-secret`, (c) `github-tampered-body`
- **Then** (a) gets the same response as a valid Standard Webhooks delivery (AC-ENDPOINT-10) and
  `stub-llm` receives from `at-hook-stub-a` an input message containing the marker, with no
  `X-Hub-Signature-256` reaching the runtime; (b) and (c) return the same `401` as
  AC-ENDPOINT-11, with no run. No Endpoint setting selects the signature format.

#### AC-ENDPOINT-38 Pull-request path filter: a webhook starts the Worker only for a new pull request touching the path
*Trace:* FR-244, FR-172, FR-180, bead adc-eye.1, inputs §34 item 6 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-16 (bead adc-eye.1, `docs/owner-review/2026-12-14-orch/adc-eye.1.md`; bead adc-eye.5.1).*
- **Given** Worker `at-prf` (by `bob`): Model `stub-a`, GitRepository `gh-test-ro` with
  **filter to** `docs`, subscriptions to `ep-hook` and `ep-bearer`; pull requests `pr-docs` and
  `pr-other` of `adc-acceptance-fixture` (§3.4); stub script `#script:echo-input`
- **When** `bob` sets the filter in the Worker form; then `hook-sender` sends to
  `at-prf-stub-a`'s external Endpoint URL on `ep-hook`, signed like `github-valid` and each with
  a unique marker, GitHub deliveries: (a) `pull_request` `opened` for `pr-docs`; (b) `opened` for
  `pr-other`; (c) `synchronize` for `pr-docs`; (d) a `push` event; (e) `opened` for a pull
  request of `adc-acceptance-other`; (f) `opened` for a pull-request number that does not exist
  in `adc-acceptance-fixture`; and `a2a-caller` makes an agent call to `at-prf-stub-a` on
  `ep-bearer`
- **Then** the Worker form shows a "filter to" field next to each GitRepository and git stores
  the path in the Worker's `gitRepositoryRefs[]` entry (`filterTo`); (a) gets the same response
  as a valid delivery (AC-ENDPOINT-10) and `stub-llm` receives from `at-prf-stub-a` an input
  message containing its marker; (b)–(e) each get `202` with `{"forwarded":false,"reason":…}`
  and start no run; (f) gets `502` with problem `filterLookup` and starts no run (no fail-open);
  the agent call on `ep-bearer` is served (non-webhook Endpoints are never filtered). Bitbucket
  Cloud (`pullrequest:created`, signature `X-Hub-Signature: sha256=…`) is not tested against a
  live Bitbucket endpoint (owner 2026-12-16); it is verified by inspection of the stub-based
  tests IT-PROXY-61 and IT-WV-11 (`07`).


---

## 6. Permission matrix row coverage (spec §5)

Columns: **A** = admin, **U0** = user with the governing flag unset, **U1** = user with the flag
set. All listed ACs are automated e2e and use direct API calls plus UI checks. For relate-edit rows
the governing flag is adminRelate on the **containing** object (*rewritten 2026-12-12 r8, inputs
§20.1:* on **that relationship** of the containing object; for Model, Connection, GitRepository
and Endpoint, on its credential relationship — the row labels "Credential bindings" now mean the
one credential and how it is sent; rows 19 and 56: Prompt and Credential have no adminRelate,
AC-PERM-30 checks the checkbox is absent). For create rows it is the
**configured** kind default adminEdit (spec §5, FR-145): U0 for the kinds whose shipped default
is adminEdit set (rows 21, 28, 35, 42, 50) and U1 for Worker and Prompt (rows 1, 14) are exercised
with install variants K and K2 (AC-PERM-32). A credential given as a Kubernetes Secret name + key
is not a console object; only the containing object's flags apply (spec §5 note 5; AC-CRED-23).
*(Revised 2026-12-16, inputs §33:)* only an admin sets, changes or removes it, whatever the
flags (rows 58–61, AC-CRED-25); for these rows U0 and U1 are both refused.

| # | Kind | Action | A | U0 | U1 |
|---|---|---|---|---|---|
| 1 | Worker | create | AC-PERM-01, AC-AUTH-10 | AC-PERM-04, AC-WORKER-01 | AC-PERM-32 (configured default set) |
| 2 | Worker | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 3 | Worker | update | AC-PERM-08 | AC-PERM-08, AC-AUTH-07 | AC-PERM-08, AC-PERM-19 |
| 4 | Worker | delete | AC-PERM-09 | AC-PERM-09, AC-AUTH-07 | AC-PERM-09 |
| 5 | Worker | delete with adminRelate set — Withdrawn in `02` (2026-12-12 round 8, inputs §20.3); delete with any relationship is refused for everyone: AC-PERM-20, AC-DEL-03 | AC-PERM-20 | — | AC-PERM-20 |
| 6 | Worker | connect (no effect) | AC-PERM-21 | AC-PERM-21 | AC-PERM-21 (no effect verified) |
| 7 | Worker | relate-edit (chain, Model, Connection, GitRepository, Endpoint subscription lists) | AC-PERM-15 | AC-PERM-10, AC-PERM-30, AC-PERM-31, AC-PROMPT-06 | AC-PERM-15 |
| 8 | Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — |
| 9 | Worker | view Endpoint URLs | AC-INVOKE-13 | AC-INVOKE-13 | AC-INVOKE-13 (`at-locked`) |
| 10 | Worker | (harness row) | Withdrawn (2026-12-10 r2: one harness for all Workers, FR-077) | — | — |
| 11 | Worker | subscribe to an Endpoint | AC-ENDPOINT-20, AC-ENDPOINT-21 | AC-ENDPOINT-08, AC-ENDPOINT-20, AC-PERM-10 | AC-ENDPOINT-20 (Endpoint adminConnect), AC-ENDPOINT-21, AC-PERM-15 (Worker adminRelate) |
| 12 | Worker | unsubscribe from an Endpoint | AC-ENDPOINT-21 | AC-ENDPOINT-08, AC-ENDPOINT-20 | AC-ENDPOINT-21, AC-PERM-15 |
| 13 | Worker | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 14 | Prompt | create | AC-PERM-01 | AC-PERM-04, AC-PROMPT-01 | AC-PERM-32 (configured default set) |
| 15 | Prompt | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 16 | Prompt | update | AC-PERM-08 | AC-PERM-08, AC-PROMPT-04 | AC-PERM-08 |
| 17 | Prompt | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 18 | Prompt | connect (add to a Worker chain) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10, AC-PERM-31 |
| 19 | Prompt | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 20 | Prompt | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 21 | Model | create | AC-PERM-01, AC-MODEL-01, AC-MODEL-15 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 22 | Model | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 23 | Model | update | AC-PERM-08, AC-MODEL-04 | AC-PERM-08 (`stub-open`) | AC-PERM-08 |
| 24 | Model | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 25 | Model | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10, AC-PERM-12 | AC-PERM-10, AC-PERM-12, AC-PERM-13, AC-PERM-31 |
| 26 | Model | relate-edit (credential reference) | AC-PERM-16 | AC-PERM-11 (`stub-open`), AC-PERM-16 (`maxTokens`) | AC-PERM-16 |
| 27 | Model | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 28 | Connection | create | AC-PERM-01 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 29 | Connection | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 30 | Connection | update (rules) | AC-PERM-08, AC-EGRESS-13 | AC-PERM-08 (`echo-userconn`) | AC-PERM-08 |
| 31 | Connection | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 32 | Connection | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 33 | Connection | relate-edit (Credential bindings) | AC-PERM-16 | AC-PERM-11, AC-PERM-24, AC-PERM-30, AC-PERM-31 | AC-PERM-16 |
| 34 | Connection | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 35 | GitRepository | create | AC-PERM-01, AC-GITREPO-14 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 36 | GitRepository | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 37 | GitRepository | update | AC-PERM-08 | AC-PERM-08 (`gh-test-open`) | AC-PERM-08 |
| 38 | GitRepository | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 39 | GitRepository | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 40 | GitRepository | relate-edit (Credential bindings) | AC-PERM-16 | AC-PERM-16 (copy of `gh-test-open`) | AC-PERM-16 (`gh-test-open-rel`) |
| 41 | GitRepository | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 42 | Endpoint | create (configured kind default adminEdit) | AC-PERM-01, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-ENDPOINT-05 |
| 43 | Endpoint | read (incl. subscribers and URLs) | AC-PERM-07, AC-ENDPOINT-19 | AC-PERM-07, AC-ENDPOINT-05 | AC-PERM-07, AC-ENDPOINT-05, AC-ENDPOINT-19 |
| 44 | Endpoint | update (type, description, external-system URL) | AC-PERM-08, AC-ENDPOINT-24 | AC-PERM-08, AC-ENDPOINT-05 (`ep-user`) | AC-PERM-08, AC-ENDPOINT-05 |
| 45 | Endpoint | enable / disable (`internal` / `external`) | AC-ENDPOINT-06, AC-ENDPOINT-07 | AC-ENDPOINT-05 (`ep-user`) | AC-ENDPOINT-05 |
| 46 | Endpoint | delete | AC-PERM-09, AC-ENDPOINT-23 | AC-PERM-09, AC-ENDPOINT-05 | AC-PERM-09, AC-ENDPOINT-05 |
| 47 | Endpoint | connect (subscribe a Worker to it) | AC-ENDPOINT-20 | AC-ENDPOINT-20, AC-PERM-10 | AC-ENDPOINT-20, AC-PERM-10 |
| 48 | Endpoint | relate-edit (Credential reference) | AC-PERM-16, AC-ENDPOINT-22 | AC-ENDPOINT-22 (`ep-user`) | AC-PERM-16, AC-ENDPOINT-22 (`ep-user-rel`) |
| 49 | Endpoint | change flags | AC-PERM-06 | AC-PERM-05 (`ep-user`) | AC-PERM-05 |
| 50 | Credential | create | AC-PERM-01, AC-CRED-01, AC-CRED-21 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 51 | Credential | read metadata | AC-PERM-07 | AC-PERM-07, AC-PERM-23 | AC-PERM-07, AC-PERM-23 |
| 52 | Credential | display value | AC-PERM-23, AC-CRED-12 | AC-PERM-23, AC-PERM-24 | AC-PERM-23, AC-PERM-25 |
| 53 | Credential | set value | AC-CRED-07, AC-CRED-09, AC-CRED-21 | AC-PERM-24 | AC-PERM-08, AC-PERM-25 |
| 54 | Credential | delete (deletes its value) | AC-PERM-09, AC-DEL-05 | AC-PERM-09, AC-PERM-24 | AC-PERM-09 |
| 55 | Credential | connect (bind to Model/Connection/GitRepository/Endpoint) | AC-PERM-11, AC-ENDPOINT-22 | AC-PERM-11, AC-ENDPOINT-22 | AC-PERM-11, AC-PERM-31, AC-ENDPOINT-22 |
| 56 | Credential | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 57 | Credential | change flags | AC-PERM-06, AC-PERM-25 | AC-PERM-05 | AC-PERM-05 |
| 58 | Model | set, change or remove a `secretRef` (new 2026-12-16, inputs §33) | AC-CRED-25, AC-CRED-23 | AC-CRED-25 | AC-CRED-25 |
| 59 | Connection | set, change or remove a `secretRef` (new 2026-12-16, inputs §33) | AC-CRED-25, AC-CRED-23, AC-CRED-24 | AC-CRED-25 | AC-CRED-25 |
| 60 | GitRepository | set, change or remove a `secretRef` (new 2026-12-16, inputs §33) | AC-CRED-25 | AC-CRED-25 | AC-CRED-25 |
| 61 | Endpoint | set, change or remove a `secretRef` (new 2026-12-16, inputs §33) | AC-CRED-25, AC-CRED-23 | AC-CRED-25 | AC-CRED-25 |

61 rows, 59 active (rows 8 and 10 withdrawn; rows 58–61 added 2026-12-16, inputs §33). Rows 6, 19 and 56 are "no effect" rows in spec §5;
they are covered by tests that prove the flag has no effect.

Cross-cutting permission rules: admin-only creation of kinds whose configured default is adminEdit
→ AC-PERM-03, AC-PERM-32, AC-ENDPOINT-05; only admin changes flags → AC-PERM-05/06; UI checkboxes
next to Save greyed for users → AC-PERM-26; server-side enforcement and reasons → AC-PERM-27;
composite checks (FR-019) → AC-PERM-15, AC-PERM-19, AC-PERM-31, AC-ENDPOINT-20, AC-ENDPOINT-21;
contains-relation rule → AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-PERM-31, AC-ENDPOINT-20…22.
Invocation modes are not a permission (spec §5 note 4) → AC-ENDPOINT-14.

---

## 7. Traceability matrix (spec ID → AC IDs)

Generated by script (regenerated 2026-12-11 r7) from the *Trace* lines of the active ACs of §5
(withdrawn ACs carry no Trace line). Every UC, FR, NFR and UI ID of `02-spec.md` appears; IDs
withdrawn in `02` are marked and are traced by no active AC. The script also checks that every
traced ID exists in `02`, that no active AC traces a withdrawn ID, and that no active AC relies on a
withdrawn AC, and it produces the inventory of §5.0. Active IDs without an AC: FR-114 (§8).

#### UC

| ID | AC IDs |
|---|---|
| UC-1 | AC-AUTH-03, AC-AUTH-04, AC-INST-01, AC-INST-03, AC-INST-04, AC-INST-06, AC-INST-07, AC-INST-12 |
| UC-2 | AC-CRED-01, AC-CRED-03, AC-CRED-04, AC-CRED-21, AC-GITOPS-05, AC-PERM-01, AC-UI-06 |
| UC-3 | AC-CRED-22, AC-CRED-23, AC-MODEL-01, AC-MODEL-02, AC-MODEL-13, AC-MODEL-14, AC-MODEL-15, AC-MODEL-16, AC-MODEL-19, AC-PERM-01, AC-PERM-02, AC-UI-06 |
| UC-4 | AC-CRED-22, AC-CRED-23, AC-EGRESS-11, AC-EGRESS-16 |
| UC-5 | AC-CRED-22, AC-GITREPO-02, AC-GITREPO-11, AC-GITREPO-14 |
| UC-6 | AC-PERM-01, AC-PERM-04, AC-PROMPT-01, AC-PROMPT-02, AC-PROMPT-03, AC-UI-06 |
| UC-7 | AC-INVOKE-13, AC-PERM-04, AC-PERM-10, AC-PERM-13, AC-PROMPT-05, AC-WORKER-01, AC-WORKER-05, AC-WORKER-13, AC-WORKER-20, AC-WORKER-21, AC-WORKER-22 |
| UC-8 | AC-WORKER-06, AC-WORKER-08, AC-WORKER-09 |
| UC-9 | Withdrawn in `02`; no active AC |
| UC-10 | AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-10, AC-ENDPOINT-11, AC-ENDPOINT-15, AC-ENDPOINT-17, AC-ENDPOINT-27, AC-ENDPOINT-30, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34, AC-ENDPOINT-36, AC-ENDPOINT-37, AC-INST-10, AC-OBS-02 |
| UC-11 | AC-PERM-06, AC-PERM-12 |
| UC-12 | AC-ENDPOINT-05, AC-PERM-03, AC-PERM-05, AC-PERM-07, AC-PERM-08, AC-PERM-10, AC-PERM-15, AC-PERM-23, AC-PERM-27, AC-PERM-32 |
| UC-13 | AC-AUTH-07, AC-DEL-01, AC-PERM-20 |
| UC-14 | AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-21, AC-CRED-23, AC-ENDPOINT-24 |
| UC-15 | Withdrawn in `02`; no active AC |
| UC-16 | AC-PERM-02, AC-PERM-16, AC-PERM-23, AC-PERM-24, AC-PERM-25, AC-PERM-30 |
| UC-17 | AC-PROMPT-04 |
| UC-18 | AC-ENDPOINT-07, AC-ENDPOINT-15, AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-15, AC-WORKER-06 |
| UC-19 | AC-CRED-22, AC-CRED-23, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-04, AC-ENDPOINT-06, AC-ENDPOINT-16, AC-ENDPOINT-18, AC-ENDPOINT-19, AC-ENDPOINT-24, AC-ENDPOINT-29, AC-PERM-01, AC-PERM-32, AC-UI-06 |
| UC-20 | AC-ENDPOINT-05, AC-ENDPOINT-06, AC-ENDPOINT-07 |
| UC-21 | AC-ENDPOINT-07, AC-ENDPOINT-08, AC-ENDPOINT-09, AC-ENDPOINT-20, AC-ENDPOINT-21, AC-ENDPOINT-24, AC-PERM-15 |
| UC-22 | AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-12, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-17, AC-ENDPOINT-27, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34, AC-ENDPOINT-35, AC-INST-10, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17 |
| UC-23 | AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-27, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34 |

#### FR

| ID | AC IDs |
|---|---|
| FR-001 | AC-AUTH-01, AC-AUTH-02, AC-AUTH-03, AC-AUTH-06 |
| FR-002 | AC-AUTH-03, AC-AUTH-04, AC-AUTH-05 |
| FR-003 | AC-AUTH-10 |
| FR-004 | AC-AUTH-07, AC-GITOPS-01 |
| FR-005 | AC-PERM-27 |
| FR-010 | AC-ENDPOINT-05, AC-PERM-05, AC-PERM-06, AC-PERM-26 |
| FR-011 | AC-ENDPOINT-05, AC-PERM-01, AC-PERM-02, AC-PERM-04, AC-PERM-32 |
| FR-012 | AC-ENDPOINT-05, AC-PERM-03, AC-PERM-04, AC-PERM-32 |
| FR-013 | AC-PERM-07 |
| FR-014 | AC-ENDPOINT-05, AC-PERM-08, AC-PERM-09 |
| FR-015 | AC-ENDPOINT-20, AC-ENDPOINT-22, AC-PERM-10, AC-PERM-11, AC-PERM-12, AC-PERM-13, AC-PERM-21, AC-PERM-31 |
| FR-016 | AC-CRED-12, AC-PERM-23, AC-PERM-24, AC-PERM-25 |
| FR-017 | AC-ENDPOINT-21, AC-ENDPOINT-22, AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-PERM-31 |
| FR-018 | AC-PERM-15, AC-PERM-16, AC-PERM-30 |
| FR-019 | AC-ENDPOINT-20, AC-ENDPOINT-21, AC-PERM-15, AC-PERM-19, AC-PERM-31 |
| FR-020 | AC-PERM-15, AC-PERM-16 |
| FR-021 | Withdrawn in `02` (2026-12-12 round 8, inputs §20.3); no active AC (AC-PERM-09, AC-PERM-20 now trace FR-037) |
| FR-022 | AC-MODEL-04, AC-PERM-08, AC-WORKER-10 |
| FR-023 | AC-CRED-25, AC-PERM-05, AC-PERM-27, AC-UI-03 |
| FR-030 | AC-CRED-03, AC-ENDPOINT-04, AC-MODEL-02, AC-MODEL-15, AC-PROMPT-03, AC-UI-06, AC-UI-07, AC-WORKER-02, AC-WORKER-03 |
| FR-031 | Withdrawn in `02`; no active AC |
| FR-032 | Withdrawn in `02`; no active AC |
| FR-033 | AC-UI-06 |
| FR-034 | AC-UI-03, AC-WORKER-12 |
| FR-035 | AC-ENDPOINT-04, AC-MODEL-02, AC-WORKER-13 |
| FR-036 | AC-GITOPS-10, AC-WORKER-23 |
| FR-037 | AC-DEL-01, AC-DEL-03, AC-ENDPOINT-23, AC-PERM-09, AC-PERM-20 |
| FR-040 | AC-CRED-01, AC-CRED-21 |
| FR-041 | AC-CRED-01, AC-CRED-12, AC-CRED-13, AC-NFR-01, AC-PERM-23 |
| FR-042 | Withdrawn in `02`; no active AC |
| FR-043 | AC-CRED-01, AC-CRED-04, AC-CRED-09, AC-CRED-21, AC-ENDPOINT-02, AC-ENDPOINT-03 |
| FR-044 | AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-PERM-24 |
| FR-045 | AC-DEL-05, AC-PERM-24 |
| FR-046 | AC-CRED-01 |
| FR-047 | AC-CRED-22, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18, AC-MODEL-01 |
| FR-048 | AC-CRED-01, AC-CRED-22, AC-CRED-23, AC-CRED-24, AC-CRED-25, AC-ENDPOINT-02, AC-ENDPOINT-18, AC-MODEL-01, AC-MODEL-02 |
| FR-050 | AC-CRED-23, AC-MODEL-01, AC-MODEL-02, AC-MODEL-08, AC-MODEL-13, AC-MODEL-14, AC-MODEL-15, AC-MODEL-16, AC-UI-07 |
| FR-051 | AC-MODEL-01, AC-MODEL-08, AC-MODEL-15 |
| FR-052 | AC-MODEL-04, AC-MODEL-16 |
| FR-053 | AC-CRED-08, AC-MODEL-06, AC-MODEL-07, AC-MODEL-18, AC-WORKER-22 |
| FR-054 | AC-MODEL-04, AC-MODEL-08, AC-MODEL-14, AC-MODEL-16 |
| FR-055 | Withdrawn in `02`; no active AC |
| FR-056 | AC-INST-04, AC-MODEL-01, AC-MODEL-02, AC-MODEL-13, AC-MODEL-16, AC-MODEL-17, AC-MODEL-20, AC-NEUT-02 |
| FR-057 | AC-MODEL-19 |
| FR-058 | AC-WORKER-22 |
| FR-060 | AC-PROMPT-01, AC-PROMPT-02 |
| FR-061 | Withdrawn in `02`; no active AC |
| FR-062 | AC-PROMPT-05, AC-PROMPT-06 |
| FR-063 | AC-GITREPO-03, AC-PROMPT-05, AC-PROMPT-10 |
| FR-064 | Withdrawn in `02`; no active AC |
| FR-065 | Withdrawn in `02`; no active AC |
| FR-066 | AC-PROMPT-04 |
| FR-067 | Withdrawn in `02`; no active AC |
| FR-070 | AC-WORKER-01, AC-WORKER-11, AC-WORKER-15, AC-WORKER-17, AC-WORKER-20, AC-WORKER-21 |
| FR-071 | AC-ENDPOINT-09, AC-WORKER-01, AC-WORKER-15, AC-WORKER-21, AC-WORKER-23 |
| FR-072 | AC-MODEL-03, AC-WORKER-02, AC-WORKER-05 |
| FR-073 | AC-WORKER-06, AC-WORKER-09 |
| FR-074 | AC-EGRESS-14, AC-GITREPO-04, AC-WORKER-07, AC-WORKER-08, AC-WORKER-09, AC-WORKER-10 |
| FR-075 | Withdrawn in `02`; no active AC |
| FR-076 | AC-DEL-01 |
| FR-077 | AC-GITREPO-13, AC-WORKER-15 |
| FR-078 | AC-INVOKE-13 |
| FR-079 | AC-WORKER-17, AC-WORKER-19 |
| FR-080 | Withdrawn in `02`; no active AC |
| FR-081 | Withdrawn in `02`; no active AC |
| FR-082 | Withdrawn in `02`; no active AC |
| FR-083 | Withdrawn in `02`; no active AC |
| FR-084 | Withdrawn in `02`; no active AC |
| FR-085 | Withdrawn in `02`; no active AC |
| FR-086 | Withdrawn in `02`; no active AC |
| FR-087 | Withdrawn in `02`; no active AC |
| FR-088 | AC-ENDPOINT-15, AC-ENDPOINT-25, AC-ENDPOINT-31, AC-ENDPOINT-36, AC-INST-12, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-INVOKE-21 |
| FR-089 | Withdrawn in `02`; no active AC |
| FR-090 | AC-CRED-23, AC-EGRESS-01, AC-EGRESS-11, AC-EGRESS-15, AC-EGRESS-16 |
| FR-091 | AC-EGRESS-02, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-07, AC-EGRESS-14, AC-GITREPO-15, AC-MODEL-07, AC-MODEL-18, AC-NFR-12 |
| FR-092 | AC-EGRESS-01, AC-EGRESS-02, AC-EGRESS-03, AC-EGRESS-09 |
| FR-093 | AC-EGRESS-06 |
| FR-094 | AC-CRED-23, AC-EGRESS-01, AC-EGRESS-06, AC-EGRESS-08, AC-EGRESS-09, AC-GITREPO-09, AC-GITREPO-15, AC-MODEL-06 |
| FR-095 | Withdrawn in `02`; no active AC |
| FR-096 | Withdrawn in `02`; no active AC |
| FR-097 | Withdrawn in `02`; no active AC |
| FR-098 | Withdrawn in `02`; no active AC |
| FR-099 | Withdrawn in `02`; no active AC |
| FR-100 | Withdrawn in `02`; no active AC |
| FR-101 | AC-EGRESS-13 |
| FR-102 | AC-GITREPO-03, AC-GITREPO-13 |
| FR-103 | AC-GITREPO-13, AC-INST-04, AC-WORKER-15 |
| FR-104 | Withdrawn in `02`; no active AC |
| FR-105 | AC-EGRESS-16, AC-WORKER-11 |
| FR-106 | AC-EGRESS-07 |
| FR-110 | AC-GITREPO-02, AC-GITREPO-14, AC-GITREPO-15 |
| FR-111 | AC-GITREPO-14, AC-PERM-10, AC-WORKER-11 |
| FR-112 | AC-GITREPO-03, AC-GITREPO-04, AC-GITREPO-09, AC-GITREPO-10, AC-GITREPO-13, AC-GITREPO-15 |
| FR-113 | AC-GITREPO-11, AC-GITREPO-15 |
| FR-114 | — (see §8) |
| FR-120 | Withdrawn in `02`; no active AC |
| FR-121 | Withdrawn in `02`; no active AC |
| FR-130 | AC-CRED-01, AC-GITOPS-05, AC-GITOPS-08, AC-GITOPS-09, AC-GITOPS-10, AC-GITOPS-11, AC-GITOPS-15, AC-INVOKE-12, AC-NFR-08 |
| FR-131 | AC-GITOPS-01, AC-GITOPS-05, AC-NFR-09 |
| FR-132 | Withdrawn in `02`; no active AC |
| FR-133 | Withdrawn in `02`; no active AC |
| FR-134 | Withdrawn in `02`; no active AC |
| FR-135 | AC-GITOPS-07, AC-GITOPS-11, AC-INST-07 |
| FR-136 | AC-GITOPS-10, AC-GITOPS-14, AC-GITOPS-15, AC-GITOPS-16 |
| FR-137 | AC-GITOPS-17 |
| FR-139 | AC-GITOPS-14, AC-WORKER-19 |
| FR-140 | AC-INST-01, AC-INST-02, AC-INST-08 |
| FR-141 | AC-AUTH-03, AC-ENDPOINT-06, AC-GITOPS-09, AC-INST-01, AC-INST-04, AC-INST-09, AC-INST-12, AC-INVOKE-14, AC-INVOKE-23, AC-MODEL-20, AC-WORKER-15 |
| FR-142 | AC-INST-01, AC-WORKER-19 |
| FR-143 | AC-INST-10 |
| FR-144 | AC-INST-03, AC-INST-04, AC-INST-05, AC-MODEL-17 |
| FR-145 | AC-ENDPOINT-05, AC-ENDPOINT-18, AC-ENDPOINT-29, AC-GITOPS-07, AC-INST-04, AC-PERM-01, AC-PERM-03, AC-PERM-26, AC-PERM-32 |
| FR-150 | AC-OBS-01, AC-OBS-09 |
| FR-151 | AC-ENDPOINT-10, AC-OBS-01, AC-OBS-02 |
| FR-152 | Withdrawn in `02`; no active AC |
| FR-153 | Withdrawn in `02`; no active AC |
| FR-154 | Withdrawn in `02`; no active AC |
| FR-155 | AC-NFR-01 |
| FR-160 | AC-GITOPS-01, AC-INVOKE-12 |
| FR-161 | Withdrawn in `02`; no active AC |
| FR-162 | Withdrawn in `02`; no active AC |
| FR-170 | AC-CRED-23, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18, AC-UI-07 |
| FR-171 | AC-ENDPOINT-04, AC-ENDPOINT-18 |
| FR-172 | AC-CRED-23, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-10, AC-ENDPOINT-11, AC-ENDPOINT-12, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-18, AC-ENDPOINT-30, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-34, AC-ENDPOINT-37, AC-ENDPOINT-38, AC-INVOKE-15 |
| FR-173 | AC-CRED-22, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-04, AC-ENDPOINT-16, AC-ENDPOINT-34 |
| FR-174 | AC-ENDPOINT-06, AC-ENDPOINT-07, AC-ENDPOINT-18, AC-ENDPOINT-29, AC-INVOKE-23, AC-PERM-32 |
| FR-175 | AC-ENDPOINT-09, AC-ENDPOINT-15, AC-ENDPOINT-19, AC-INVOKE-13, AC-INVOKE-14, AC-WORKER-23 |
| FR-176 | AC-ENDPOINT-06, AC-ENDPOINT-07, AC-ENDPOINT-19, AC-INST-10 |
| FR-177 | AC-ENDPOINT-08, AC-ENDPOINT-16, AC-ENDPOINT-20, AC-ENDPOINT-21, AC-PERM-10, AC-PERM-15, AC-WORKER-10, AC-WORKER-11 |
| FR-178 | AC-ENDPOINT-08, AC-ENDPOINT-09 |
| FR-179 | AC-ENDPOINT-07, AC-ENDPOINT-08, AC-ENDPOINT-11, AC-ENDPOINT-12, AC-ENDPOINT-17, AC-ENDPOINT-30, AC-ENDPOINT-33, AC-ENDPOINT-37 |
| FR-180 | AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-30, AC-ENDPOINT-35, AC-ENDPOINT-36, AC-ENDPOINT-38, AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17 |
| FR-181 | AC-CRED-09, AC-ENDPOINT-24 |
| FR-182 | AC-AUTH-02, AC-ENDPOINT-25, AC-INVOKE-12 |
| FR-183 | AC-DEL-03, AC-ENDPOINT-23 |
| FR-184 | AC-ENDPOINT-22, AC-PERM-16 |
| FR-185 | AC-ENDPOINT-25, AC-INST-01, AC-INST-12, AC-NEUT-02 |
| FR-186 | AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-18, AC-ENDPOINT-19, AC-ENDPOINT-30, AC-ENDPOINT-35, AC-ENDPOINT-36, AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-WORKER-11, AC-WORKER-20 |
| FR-187 | AC-ENDPOINT-15, AC-ENDPOINT-31, AC-INVOKE-16 |
| FR-188 | AC-ENDPOINT-31, AC-INST-12 |
| FR-189 | AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-35, AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17 |
| FR-190 | Withdrawn in `02`; no active AC |
| FR-191 | AC-ENDPOINT-32, AC-ENDPOINT-37, AC-NFR-01 |
| FR-192 | AC-AUDIT-09, AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-32, AC-ENDPOINT-34 |
| FR-200 | AC-DEL-03, AC-ENDPOINT-23, AC-PERM-20 |
| FR-205 | AC-EGRESS-11, AC-MODEL-02 |
| FR-206 | AC-EGRESS-11 |
| FR-213 | AC-GITREPO-02, AC-GITREPO-14 |
| FR-214 | AC-GITREPO-14, AC-GITREPO-15 |
| FR-215 | AC-GITREPO-03, AC-GITREPO-14 |
| FR-216 | AC-GITREPO-02, AC-GITREPO-03 |
| FR-217 | AC-GITREPO-14, AC-GITREPO-15 |
| FR-226 | AC-ENDPOINT-02 |
| FR-240 | AC-CRED-01, AC-DEL-05 (new 2026-12-12 r9, inputs §21.2) |

#### NFR

| ID | AC IDs |
|---|---|
| NFR-001 | AC-CRED-12, AC-CRED-13, AC-EGRESS-08, AC-ENDPOINT-32, AC-INST-02, AC-NFR-01 |
| NFR-002 | AC-NFR-01, AC-PERM-23 |
| NFR-003 | AC-EGRESS-01, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-08, AC-ENDPOINT-31, AC-INVOKE-21, AC-MODEL-06, AC-MODEL-18, AC-NFR-12 |
| NFR-004 | AC-AUTH-09, AC-INST-10 |
| NFR-005 | Withdrawn in `02`; no active AC |
| NFR-006 | AC-INST-02 |
| NFR-007 | Withdrawn in `02`; no active AC |
| NFR-008 | Withdrawn in `02`; no active AC |
| NFR-010 | AC-MODEL-20, AC-NEUT-02, AC-NEUT-03 |
| NFR-011 | AC-GITOPS-17, AC-WORKER-19 |
| NFR-012 | Withdrawn in `02`; no active AC |
| NFR-020 | AC-OBS-01, AC-OBS-09 |
| NFR-021 | AC-INST-01 |
| NFR-030 | Withdrawn in `02`; no active AC |
| NFR-031 | AC-ENDPOINT-25, AC-NFR-10, AC-NFR-11 |
| NFR-040 | Withdrawn in `02`; no active AC |
| NFR-041 | Withdrawn in `02`; no active AC |
| NFR-042 | Withdrawn in `02`; no active AC |
| NFR-043 | Withdrawn in `02`; no active AC |
| NFR-044 | Withdrawn in `02`; no active AC |
| NFR-045 | Withdrawn in `02`; no active AC |
| NFR-050 | AC-AUDIT-09, AC-ENDPOINT-34, AC-GITOPS-01 |
| NFR-051 | Withdrawn in `02`; no active AC |
| NFR-060 | Withdrawn in `02`; no active AC |

#### UI

| ID | AC IDs |
|---|---|
| UI-1 | AC-AUTH-03, AC-INVOKE-12, AC-UI-01 |
| UI-2 | AC-ENDPOINT-19, AC-PERM-03, AC-UI-02 |
| UI-3 | AC-PERM-01, AC-PERM-05, AC-PERM-26, AC-PERM-32 |
| UI-4 | AC-PERM-08 |
| UI-5 | AC-CRED-22, AC-CRED-23, AC-ENDPOINT-18, AC-ENDPOINT-20, AC-PERM-10, AC-PERM-12 |
| UI-6 | AC-ENDPOINT-21, AC-PERM-15, AC-PERM-16, AC-PERM-30 |
| UI-7 | AC-ENDPOINT-20, AC-PROMPT-06, AC-WORKER-01, AC-WORKER-02, AC-WORKER-11, AC-WORKER-15, AC-WORKER-20, AC-WORKER-21, AC-WORKER-22 |
| UI-8 | AC-WORKER-06 |
| UI-9 | Withdrawn in `02`; no active AC |
| UI-10 | Withdrawn in `02`; no active AC |
| UI-11 | Withdrawn in `02`; no active AC |
| UI-12 | AC-CRED-09, AC-CRED-12, AC-CRED-21, AC-CRED-22, AC-PERM-23 |
| UI-13 | Withdrawn in `02`; no active AC |
| UI-14 | AC-PERM-27, AC-UI-03, AC-WORKER-12 |
| UI-15 | AC-DEL-01, AC-DEL-03, AC-DEL-05, AC-ENDPOINT-23 |
| UI-16 | Withdrawn in `02`; no active AC |
| UI-17 | AC-ENDPOINT-30, AC-ENDPOINT-35, AC-INVOKE-13, AC-INVOKE-14, AC-WORKER-06 |
| UI-18 | AC-GITREPO-11, AC-GITREPO-14 |
| UI-19 | AC-CRED-22, AC-MODEL-01, AC-MODEL-13, AC-MODEL-14, AC-MODEL-19, AC-MODEL-20 |
| UI-20 | Withdrawn in `02`; no active AC |
| UI-21 | AC-CRED-22, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18, AC-ENDPOINT-29, AC-INVOKE-23, AC-PERM-26, AC-PERM-32 |
| UI-22 | AC-ENDPOINT-06, AC-ENDPOINT-19, AC-ENDPOINT-30, AC-ENDPOINT-35, AC-INVOKE-14 |
| UI-40 | AC-DEL-01, AC-DEL-03, AC-PERM-20 |
| UI-43 | AC-EGRESS-11 |
| UI-50 | AC-UI-07 |
| UI-51 | AC-UI-07 |
| UI-52 | AC-UI-07 |
| UI-53 | AC-UI-07 |
| UI-54 | AC-UI-08 |

---

## 8. Spec items not (fully) testable

| Item | Status | Reason |
|---|---|---|
| FR-114 (map GitRepositories to kagent workspaces) | Not tested | Future behaviour (kagent 1.2 multi-repo); not MVP. |
| Withdrawn spec items (listed as "Withdrawn in `02`" in §7) | Withdrawn in `02` | Traced by no active AC; the corresponding ACs are withdrawn (§5). |
| Spike-dependent requirements (FR-066; UC-13 2a in-flight tasks) *(2026-12-14 G1: both answered by SP-18 and SP-17 — FR-066 for new conversations, `09` A-67 for open ones (AC-PROMPT-04); UC-13 2a facts in `06` V-11; `09` A-66 answered 2026-12-14 — left to the runtime, the UI says so (`02` UI-40); still no AC)* *(2026-12-12 G1 consistency: FR-044, FR-053, FR-088, FR-106, FR-180 `returnImmediately` and Q-41 request form answered by SP-01, SP-02, SP-03, SP-07, SP-32, SP-35, SP-36; FR-044 for a store outside Kubernetes waited for owner decisions `09` A-59, A-60, and A-61 for running conversations — AC-PERM-24, AC-CRED-07, -08; answered 2026-12-14, `00` §26.2 item 4)* | *Pending spike* | The ACs marked *Pending spike* assert only the requirement; they are decided when the spikes of `09` group B report (§2.2). UC-13 2a (in-flight tasks on Worker deletion, SP-17) has no AC: `02` defines no behaviour. |
| FR-113 branch-name enforcement | Not tested (by decision) | The console prescribes and enforces no branch names; only the reminder (AC-GITREPO-11) is tested. |
| FR-134 status vocabulary and `Error/SyncTimeout` | Withdrawn in `02` (2026-12-11 r7: A-28) | The status ACs are withdrawn (AC-CRED-05, -15, AC-WORKER-14, AC-GITOPS-02…04, -12). |
| FR-131 commit format, FR-136 repo layout, FR-040 Credential types, FR-090 Prefix/Exact rules (*Exact withdrawn 2026-12-12 round 8, inputs §20.5: prefix only, AC-EGRESS-09/11*) | Accepted 2026-12-11 r7 (A-31, `00` §19.5) | Asserted: actor's IdP subject in the commit message (AC-GITOPS-01), ConfigMaps with the kind annotation (AC-GITOPS-10), generated runtime manifests committed with the console change (AC-GITOPS-15); the envelope keys of §2.4 are test parameters. |
| FR-054 / FR-050 "not sent" for fields the runtime defaults itself | Partially | Where the runtime sends its own default for an unset field (e.g. Anthropic `max_tokens`, `research/kagent-modelconfig.md`), only the runtime model configuration (no field set by the console) is asserted (AC-MODEL-14). |
| Bedrock inference requests (FR-050, FR-054 for `bedrock`) | Form, storage and runtime configuration only — **Post-MVP** (2026-12-12 r9, inputs §21.7: Bedrock is not tested for the MVP) | Bedrock fields are shown and provider-required fields have defaults in the values file (inputs §19.6 Q-52); how kagent authenticates to Bedrock is a spike (`09` group B, SP-38 deferred); no AC sends a Bedrock inference request until it reports. |
| OpenAI (Codex) Models (FR-050, FR-054, FR-056 for `openai`, FR-057) | **Post-MVP** (2026-12-12 r9, inputs §21.8) | AC-MODEL-19 and the Post-MVP clauses of AC-MODEL-02, -13, -14, -16, -17, -18, -20 are kept for later; SP-37 deferred. |
| FR-056 "option still used by a Model" | Tested | Removal of a used model, a field with a value and a used allowed value (AC-MODEL-17; "option" includes allowed values — Design default (r7, not a product-owner decision), §9 I-38). |
| FR-176 side without DNS configuration ("DNS not managed") | Partially | Only the "not managed" display is checked (AC-ENDPOINT-19). |
| FR-188 separate internal and external proxy deployments | Configuration only | The MVP deploys one proxy; AC-INST-12 inspects that the values can configure two. |
| FR-189 push-notification callback delivery | MVP-should clause | Delivery is done by the runtime directly to the caller; AC-ENDPOINT-35 asserts the config is accepted and passed through. |
| FR-192 isolation of tasks between Endpoints | MVP-should clause | Depends on the runtime's task ownership per identity; AC-ENDPOINT-34. |
| FR-185 replacement of the Inbound Auth Proxy after the MVP | Not tested | Post-MVP; AC-NEUT-02 checks only that the Endpoint object model contains no proxy-specific concepts. |
| FR-079 Skills presets | Depends on the platform | AC-WORKER-17 needs a Skill source the default AgentTemplate can reference and the agent can reach. |
| FR-137 (switchable Storage Backend), NFR-011 | Inspection only | Cannot be demonstrated with a single backend; AC-GITOPS-17 checks the preconditions. NFR-012 is withdrawn (`00` §32). |
| Open questions Q-46…Q-57 | Answered or closed (2026-12-11 r7 third set, inputs §19.6) | Asserted where testable: AC-DEL-03 (Q-46), AC-WORKER-23 (Q-47), AC-PROMPT-05 (Q-48), AC-EGRESS-09 (Q-49), §2.4 / AC-ENDPOINT-10, -11 (Q-50), AC-INVOKE-23 (Q-51), AC-ENDPOINT-04 (Q-54), AC-ENDPOINT-14 (Q-55); Q-56 / Q-57 design defaults: AC-WORKER-19, AC-GITOPS-14, AC-CRED-02/-16/-17 withdrawn. |
| Open question Q-58 (GitHub as a webhook sender) | Answered (2026-12-11 r7, inputs §19.7) | Asserted with `hook-sender` GitHub-format modes: §2.4, AC-ENDPOINT-37; no AC uses a real GitHub delivery. |
| Initial Connections to-do list (spec §4.11) | Not acceptance scope | Informational, not a product feature. |
| AWS SigV4-signed Connections (spec §1.5; 06 GAP-19) | Not tested (post-MVP) | *New 2026-12-12 r9 (inputs §21.9):* SP-06 deferred; no AC-EGRESS / AC-CRED criterion asserts SigV4 signing. |

---

## 9. Issues found in the spec / ADRs (for resolution before MVP acceptance)

Issues I-1…I-36 are kept with their IDs; those about removed features are withdrawn. I-37…I-40 were resolved by inputs §19.6 (r7 third set); I-41 by inputs §19.7.

| ID | Issue | Status |
|---|---|---|
| I-1 | FR-136/Q-15 proposed committing Runtime-Adapter output manifests to git. | RESOLVED — ADR-001; AC-NEUT-01. *Superseded 2026-12-11 r7 (`00` §19.5, A-28):* the generated manifests are committed (FR-136, ADR-002); AC-NEUT-01 revised (now AC-GITOPS-15, 2026-12-16). |
| I-2 | No requirement said how a Runtime Agent learns the agent-visible address of its Connections. | RESOLVED — FR-102 (A-27 accepted r7). |
| I-3 | Agent capabilities (HTTP requests, git) were undefined. | RESOLVED — own harness image with `curl` and `jq` (FR-077, FR-103); AC-GITREPO-13. |
| I-4 | FR-072 said creating a Model can create a duplicate Runtime Agent name. | RESOLVED. |
| I-5 | Clone instructions for API-only GitRepositories. | SUPERSEDED r2 — GitRepository has no variants. |
| I-6 | No status code for blocked deletes; no sync timeout. | WITHDRAWN r7 — sync timeout withdrawn (A-28, `00` §19.5). *r7 third set:* blocked deletes are required (inputs §19.6 Q-46, FR-037; AC-DEL-03); the error names the referencing objects. *Round 8 (inputs §20.3, §20.21):* the status is `409` `inUse` with `contains` and `referrers` (FR-200). |
| I-7 | UC-2 did not cover a commit failure after the value was written. | RESOLVED. |
| I-8 | 404 for an unknown target vs 401 for a bad signature allows enumeration. | RESOLVED — accepted (inputs §13.10); AC-ENDPOINT-17. |
| I-9 | No timing targets for readiness, value pick-up, reload or ingress/DNS changes. | WITHDRAWN r7 — not requested (`00` §19.1); ACs wait for conditions (§2.2). |
| I-10 | Initial Connections not expressible with static injection. | SUPERSEDED r2 — not acceptance scope. |
| I-11 | NFR-043 measurement point. | SUPERSEDED — NFR-043 withdrawn. |
| I-12 | kagent ModelConfig has no Anthropic reasoning field. | SUPERSEDED r7 — Model fields follow the Helm-defined kagent ModelConfig fields (FR-056). |
| I-13 | A branch restriction cannot be enforced at the egress layer. | RESOLVED — reminder only (AC-GITREPO-11). |
| I-14 | Endpoint-generated Credential flags. | RESOLVED r6 — no inline creation (FR-047). |
| I-15 | Prompts rendered through kagent templating. | RESOLVED — AC-PROMPT-10. |
| I-16 | FR-141 required both base URLs. | SUPERSEDED r7 — base-URL policy withdrawn (A-19); *r7 third set:* greyed checkbox and upgrade blocked (inputs §19.6 Q-51; AC-INVOKE-23). |
| I-17 | Caller authentication undecided. | RESOLVED r2 — Endpoint types (FR-172). |
| I-18 | Ownership of the Inbound Auth Proxy. | RESOLVED r2 — FR-185. |
| I-19 | Reasoning Helm flag and status condition. | SUPERSEDED r3. |
| I-20 | Harness-selection denial reason. | SUPERSEDED r2. |
| I-21 | adminRelate on Prompt and Credential has no effect. | RESOLVED — AC-PERM-30. SUPERSEDED r8 (inputs §20.1): no object carries adminRelate. |
| I-22 | Inline text: content vs composition. | RESOLVED — AC-PERM-15. SUPERSEDED r8 (inputs §20.1, §20.17): a locked inline entry's text cannot be edited; it can be moved (AC-PERM-15). |
| I-23 | Order of the `404` and `401` checks. | RESOLVED r6 — FR-179; AC-ENDPOINT-17, -33. |
| I-24 | Endpoint-specific DNS records. | RESOLVED r6 — FR-176; `DNS_RECORD`. |
| I-25 | Observation point for FR-187. | RESOLVED r6 — agentgateway access log and variant R (AC-ENDPOINT-15, -31). |
| I-26 | The kagent controller honouring the A2A 1.0 request form (Q-41) is unverified; AC-ENDPOINT-14 and AC-INVOKE-15…17 depend on it. | **RESOLVED 2026-12-12 G1** — SP-32 verified all three request forms on kagent 1.1.0-beta1 (`06` V-25); the *Pending spike* marks of these ACs are resolved. |
| I-27 | Status code for a disallowed mode marked "proposed". | RESOLVED r6. |
| I-28 | `GetTask` / agent card on `webhook` Endpoints. | RESOLVED r7 — every `webhook` body is encapsulated (A-41), agent card removed (A-39); AC-ENDPOINT-30, -36. |
| I-29 | Stripping of `Authorization` and the signature header. | RESOLVED — FR-191; AC-ENDPOINT-32. |
| I-30 | Credential value generation was "MAY". | RESOLVED r7 — text field + **Generate** (FR-043, A-44); AC-CRED-21 MVP-must. |
| I-31 | A2A `SendMessage` bodies on a `webhook` Endpoint. | RESOLVED r7 — encapsulated (A-41); AC-ENDPOINT-36. No `400` remains (inputs §19.6 Q-55). |
| I-32 | Agent card vs FR-187. | WITHDRAWN r7 — agent card removed (A-39). |
| I-33 | Behaviour when the Helm model list no longer contains a used model. | RESOLVED r7 — the upgrade fails (A-42, FR-056); AC-MODEL-17. |
| I-34 | Client-supplied identity headers not enumerated. | RESOLVED r7 — A-46 accepted (FR-191); §2.4. |
| I-35 | Webhook accept timeout and dedupe vs conversion in agentgateway. | WITHDRAWN r7 — no dedupe, no accept timeout (A-40); immediate return is a spike. |
| I-36 | Attribution of `400`/`405`/`202` to the proxy. | RESOLVED r6 — agentgateway (FR-179). |
| I-37 | FR-045 ("deleting a Credential deletes its value") does not say whether it also applies to a Credential that references a pre-existing secret/ESO entry (inputs §13.8). | RESOLVED (r7 third set; Design default (r7, not a product-owner decision), Q-57) — Credentials are always console-created; there is no pre-existing entry to protect; AC-DEL-05 covers the only case. |
| I-38 | FR-056 "option still used by a Model" (A-42) does not define "option" (e.g. an allowed value of a field). | RESOLVED (r7 third set; Design default (r7, not a product-owner decision)) — an "option" includes an allowed value of a field; AC-MODEL-17 (m4). |
| I-39 | With A-41 no case remains in which a test can observe `400 modeNotAllowedForEndpointType` (`open` and `bearer-token` serve every mode; `webhook` encapsulates every body). | RESOLVED (r7 third set) — `400 modeNotAllowedForEndpointType` withdrawn; other `4xx` owned by the design (inputs §19.6 Q-55). |
| I-40 | HMAC verification ACs (AC-ENDPOINT-10, -11, -26, -33) need a signature format. | RESOLVED (r7 third set) — Standard Webhooks v1 (inputs §19.6 Q-50); §2.4 parameter; AC-ENDPOINT-26 withdrawn. |
| I-41 | *(New r7 third set.)* GitHub, the sender in the inputs' examples (Endpoint `github`), signs with `X-Hub-Signature-256` and cannot produce Standard Webhooks signatures (inputs §19.6 Q-50); a real GitHub delivery would be rejected with `401`. | RESOLVED (r7, inputs §19.7 Q-58) — `X-Hub-Signature-256` is accepted as well; §2.4, AC-ENDPOINT-37. |

---

## 10. Exit criteria for MVP acceptance

The MVP is accepted when **all** of the following hold, evidenced in one test report for one
release candidate (chart version and image digests, incl. the harness image, recorded):

1. **Spikes decided**: every AC marked *Pending spike* (~~23~~ 1 active AC, §5.0; *recounted
   2026-12-12 r9; recounted 2026-12-12 G1 consistency — AC-PROMPT-04; AC-PERM-24, AC-CRED-07,
   -08 wait for owner decisions `09` A-59…A-61; 2026-12-14 G1: 0 — AC-PROMPT-04 now waits for owner decision `09` A-67, AC-AUTH-03 for `09` A-70; 2026-12-14 owner reviews, `00` §26: all those owner decisions answered, none waiting*) has its spike result recorded and, where the
   result required it, the AC revised to the product owner's decision.
2. **All MVP-must ACs pass** (~~184~~ 186 active, §5.0; *recounted 2026-12-12 r9:* AC-INST-10 is no
   longer split, AC-MODEL-19 is Post-MVP; *2026-12-16:* + AC-CRED-25, AC-ENDPOINT-38; withdrawn and Post-MVP ACs are not executed):
   automated ones in two consecutive full runs on a freshly installed environment (AC-INST-01
   from an empty GitOps repo), manual ones once with recorded evidence.
3. **MVP-should ACs** (14 active, §5.0; *recounted 2026-12-12 r9*): each passes or has a waiver
   signed off by the product owner (reason, follow-up ticket).
4. **Permission matrix**: all ~~55~~ 59 active rows of §6 (*2026-12-16:* rows 58–61, inputs §33) pass in every applicable column, including the
   three "no effect" rows (AC-PERM-29); the contains-relation ACs AC-PERM-15, -16, -30, -31 and
   AC-ENDPOINT-20…22 pass; the configured per-kind defaults govern creation for every kind
   (AC-PERM-01, -03, -32).
5. **Credentials**: AC-CRED-21…24 (value text field with Generate; a Credential or a Kubernetes
   Secret name + key in every credential field; no lifecycle management of Kubernetes Secret
   references; no check against naming a Credential's Secret), AC-PERM-23 (display at any time
   with permission) and AC-DEL-05 (deletion deletes the value) pass.
6. **Secret hygiene**: AC-CRED-13 (GitOps history) and AC-NFR-01 (logs, telemetry, events,
   responses, ConfigMaps, browser storage) are clean on the final run, and AC-ENDPOINT-32 (header
   stripping) passes; no exceptions.
7. **Models**: AC-MODEL-01, -02, -13, -14, -16, -17, -20 and AC-WORKER-22 pass — API endpoint
   and credential required, provider-specific fields defined in the Helm chart (chart defaults =
   kagent defaults, installer-removable), empty fields neither stored nor sent, set fields sent,
   Helm upgrade blocked for used models and fields with values, and the Model URL/path message on
   the Worker (*revised 2026-12-12 r9, inputs §21.7, §21.8:* Anthropic only; AC-MODEL-19,
   provider-change confirmation, and the Post-MVP clauses are not run); inference not via
   agentgateway (AC-MODEL-18).
8. **Setup-only console and call path**: AC-INVOKE-12…17 pass — Endpoint URLs as specified (incl.
   the `https://api.example.com` → `…/github/review-alpha` and `…/github/review-beta` example),
   sync, async and sync-streaming calls chosen per request with A2A 1.0 through Inbound Auth Proxy
   → agentgateway → kagent controller → Runtime Agent, for internal and external callers alike
   (AC-ENDPOINT-31), with only A2A 1.0 names in use (AC-ENDPOINT-35).
9. **Endpoints**: every MVP-must AC-ENDPOINT AC passes — the three types, ingress routes per side
   and side DNS, disabling, subscription required (`404`), no fan-out, HMAC and bearer-token
   authentication (`401`), the check order of §2.4, webhooks input-only
   with A2A bodies encapsulated (AC-ENDPOINT-30, -36), path remainder and query verbatim to
   agentgateway (AC-ENDPOINT-15), one identity per Endpoint, one Endpoint per token, reload without
   restart, handling by the Inbound Auth Proxy with the console down.
10. **End-to-end correlation**: AC-OBS-01 passes for a single agent call.
11. **GitOps storage and runtime-free API**: AC-GITOPS-01, -10, -11, -15 (formerly AC-NEUT-01) and
    AC-NEUT-02 pass.
12. **MVP ingress profile**: AC-INST-10 passes on the local kind dev cluster behind the
    Cloudflare tunnel (*revised 2026-12-12 r9, inputs §21.1; was "on AWS API Gateway →
    agentgateway on EC2/kind", now post-MVP*). *(2026-12-12, docs baseline, inputs §22.3:* the
    MVP is installed on a fresh cluster, not on the spike cluster `agent-dev-console-dev`
    that §3.1 and AC-INST-10 name; for the MVP `10` §7 replaces this section.)*
13. **No open defects** of severity 1 (security, data loss, secret exposure) or severity 2
    (MVP-must function broken without workaround).
14. **Traceability**: §7 shows every active UC/FR/NFR/UI of `02` covered by at least one active AC
    (or justified in §8) and no withdrawn spec item traced by an active AC.

---

## 11. Assumptions

| ID | Assumption |
|---|---|
| A-1 | Every UI action has a REST API equivalent and the API publishes an OpenAPI document (spec §3 notation; AC-NEUT-02). |
| A-2 | Runtime Agents on the platform harness (this project's image) have a shell tool that a model can drive by tool calls, with `curl`, `jq` and `git` available (FR-103; AC-GITREPO-13). |
| A-3 | The console publishes, per Worker, the agent-visible address of each attached Connection/GitRepository (FR-102). |
| A-4 | The egress path can be configured to trust the test CA of `echo-origin`. |
| A-5 | The test environment collects Runtime Agent, Inbound Auth Proxy and agentgateway (incl. its inbound access log with the raw request target) stdout logs into Loki. |
| A-6 | The console API returns the trace ID of each request; the Inbound Auth Proxy accepts and propagates a caller-supplied W3C `traceparent` (FR-151). |
| A-7 | `stub-llm` is reachable as a Model API endpoint directly from the kagent runtime, in Anthropic mode and (post-MVP, inputs §21.8) in OpenAI mode, and the runtime can be configured to trust its test CA. |
| A-8 | The harness may inject faults: scale ArgoCD, console and proxy workloads, block network paths, revoke credentials, make `stub-dns` reject writes, block ESO refreshes, and delete runtime objects. |
| A-9 | Runtime Agents are observable as cluster objects named `<worker-name>-<model-name>` (inputs §15.3). |
| A-10 | The test harness acts as a caller of Endpoint URLs with the credential values displayed by `alice` at fixture time, or the values of `ext-creds` it created itself. |
| A-11 | The test secret/ESO store supports ESO `PushSecret` and pre-created entries (inputs §13.8). *Revised 2026-12-12 r9 (inputs §21.2):* the MVP store is Vault (KV v2) in the same kind cluster; ESO `PushSecret` with `deletionPolicy: Delete` deletes a Vault path (SP-24); pre-created entries are no longer needed (withdrawn r7). *(2026-12-12 G1: verified by SP-24 — the whole path, all versions.)* |
| A-12 | The platform's default AgentTemplate can be configured through the fixture Helm values to include the `stub-mcp` tool and the `adc-test-skill` Skill (inputs §13.2). |
| A-13 | Withdrawn (2026-12-10 r3: there is no Helm reasoning switch). |
| A-14 | agentgateway's A2A backend is a Helm value, so variant R can point it at `agent-recorder` without changing console behaviour. |
| A-15 | The Helm DNS configuration can point at `stub-dns`, and the ingress configuration at ingress classes available in the test cluster (FR-141, FR-176). |
| A-16 | Withdrawn (2026-12-11 r7: whether the kagent controller honours the A2A request form is a spike, Q-41; see §2.2). |
| A-17 | The kagent ModelConfig provider blocks send the fields of the FR-056 table to the providers' APIs as documented in `research/kagent-modelconfig.md` (e.g. OpenAI `reasoningEffort` as `reasoning_effort` with Chat Completions — post-MVP, inputs §21.8), so `stub-llm` can observe them (FR-054). |
| A-18 | Install variants K, K2, F and M (§4.1) differ from the fixture install only in the per-kind defaults or the model and field definitions, and are applied (or, for M, attempted) by `helm upgrade` on a running release. |
| A-19 | The release documents in which namespace a Kubernetes Secret named by a credential reference (FR-048) is looked up; the harness creates `ext-creds` there. |
