# adc-eye.5.3 — Release 0.2 check: test coverage and security sweep

Scope: everything merged from v0.1 (0f50ed5) to main, PRs #231-#263. This is the second pass
after PR #259 (adc-eye.5 items 2 and 4). It checks the 0.2 focus areas again, adds the tests
that were missing and records what is left. Full results are in the comment on bead
adc-eye.5.3. No item below needs an owner decision. There are no new beads.

## Tests added (this PR)

- `pkg/api/secretref_test.go` TestSecretRefAdminOnlyPatch: the secretRef rule (docs/00 §33)
  also holds for a JSON Merge Patch (E7). Before this, only POST and PUT were tested. A user's
  patch that sets, changes or removes a secretRef gets 403 `secretRefAdminOnly` and commits
  nothing. A user may still patch another field or rename the object; the secretRef stays.
- `pkg/api/writes_test.go` TestCredentialSourceNotWritable (adc-eye.10): `spec.source` in a
  create, replace or patch is ignored for admins and users alike. A new Credential's key is
  always `remoteKeyPrefix + its own id` in the configured store, so a write cannot point a
  Credential at another Credential's store entry.
- `pkg/inbound/prfilter_test.go` TestPRFilterBitbucketNextOffAPIHost: a Bitbucket diffstat
  `next` link that points off the API host is refused, and the credential is not sent there.
- `pkg/inbound/prfilter_test.go` TestHandlerPRFilterFailureLeaksNothing: when the provider API
  fails, the 502 answer names no repository, Secret or provider text. Neither the answer nor the
  proxy log carries the credential, even when the provider echoes it.
- `charts/adc/gateways_test.go` TestNoSideExposureWithoutIngress (adc-eye.11): without
  `inbound.<side>.ingress` the chart renders only the edge, egress and kagent ingress Gateways,
  and adc-config carries no side ingress, so no side route is generated.
- `cmd/adc-console/telemetry_test.go` TestTelemetryExportsNoSecrets (adc-eye.17): these never
  reach an exported span or the stdout log:
  - the OIDC code and state in the query;
  - the session cookie and Authorization header;
  - a request body holding a value or a prompt;
  - the bearer token, query and body of a tracedClient call.

## Security: residual items (Low or informational, no action)

1. LOW, informational (adc-eye.1): to check a GitHub Enterprise path filter, the Inbound Auth
   Proxy calls `https://<GitRepository host>/api/v3/...` with the repository credential.
   - Where the credential goes: the same host the GitRepository already sends it to (git
     clone). Under the owner's answer of 2026-12-16 (docs/00 §34 item 5, adc-0ob.6 item 4),
     whoever may edit the GitRepository URL may choose that host.
   - What is new: the call now starts in the proxy pod's network position. It is a GET only.
     The provider's answer is never returned, only 200/202/502.
   - Default: GitRepositories are adminEdit.
2. Informational: the proxy reads a webhook body in full before it checks the signature, with
   no size limit. This dates from before 0.2: docs/04 T-13 and docs/00 §19.6 removed all
   payload limits. 0.2 adds one JSON parse, and only of a verified body.
3. Informational: traceparent now also goes to the IdP (since #246) and to the git provider
   API (PR filter). It carries trace ids only.

## Checked, no issue

- secretRef admin-only: the API has one write path, `save`, behind POST, PUT and PATCH,
  including renames. The API has no clone or import endpoint. A user may still change where a
  credential is sent (Model baseUrl, origin URL, git url). The owner accepted this
  (docs/00 §33, §34 item 5).
- PR path filter:
  - filterTo is validated: no leading or trailing `/`, no empty, `.` or `..` segment, no
    control characters, at most 1024 bytes. It is allowed only on gitRepositoryRefs.
  - Glob characters are literal, and paths are matched segment by segment.
  - The filter runs only after the signature is verified. Tests check this: an unsigned
    delivery gets 401 and causes no API call.
  - The API host comes from the GitRepository, never from the delivery.
  - Redirects and `next` links must stay on the API host.
  - Answers are capped at 16 MiB.
- Telemetry:
  - otelhttp records no headers or bodies.
  - The exporter strips url.query and userinfo.
  - Log keys that look like secrets are dropped.
  - An invalid endpoint value is not echoed.
- Moving secret store, ingress and DNS out of the adapter (adc-eye.19), and the remote key
  prefix (adc-eye.10):
  - The key is the prefix plus the console-made UUID; the source is set only by the console.
  - The ESO, Gateway API and worked-example goldens are still in place. The worked example
    covers ExternalSecret, HTTPRoute and the routes ConfigMap. The PushSecret is covered by
    `credential-other-store.golden.yaml`.
  - The chart's ClusterSecretStore is limited to the console and runtime namespaces (#259).
- Ingress profile (adc-eye.11):
  - `profile: none` renders no edge Gateway and no console route.
  - The shipped values have no `inbound.<side>.ingress`, so no side route and no side Gateway
    are generated by default (TestNoSideIngressByDefault, TestNoSideExposureWithoutIngress,
  TestEdgeProfile).
- E38 and Config.harness (#257), and runtime.adapter (adc-eye.7):
  - E38 gives 404 (TestNoPlatformHarness) and /config has no harness.
  - The UI has no harness (worker.test.tsx), and the OpenAPI and web code have no leftovers.
  - The runtime.adapter code and its tests are gone.
- depguard import rules: `make lint` is green.
